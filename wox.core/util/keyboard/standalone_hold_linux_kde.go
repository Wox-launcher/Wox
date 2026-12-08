//go:build linux && cgo

package keyboard

/*
#cgo LDFLAGS: -ldl
#include <stdlib.h>
struct wox_kde_relay;
int wox_kde_relay_open(int source, const char *name, struct wox_kde_relay **out);
void wox_kde_relay_close(struct wox_kde_relay *relay);
*/
import "C"

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"
	"wox/util"
	"wox/util/window"

	"github.com/godbus/dbus/v5"
	"golang.org/x/sys/unix"
)

const (
	kdeEVIOCGrab  = 0x40044590
	kdeSynDropped = 3
)

var kdeHoldActive atomic.Bool

// kdeHoldRelay forwards a grabbed keyboard through a uinput clone. KWin's normal
// global shortcuts process injected keys too, so replay through a compositor
// shortcut would just trigger the same binding again.
type kdeHoldRelay struct {
	code    uint16
	bus     *dbus.Conn
	handler RawKeyHandler
	wake    int
	done    chan struct{}
	stop    sync.Once
	devices []*kdeRelayDevice
	pressed *kdeRelayDevice

	tapMu     sync.Mutex
	tapDevice *kdeRelayDevice
	tapWindow string
}

type kdeRelayDevice struct {
	path      string
	fd        int
	virtualFD int
	virtual   *C.struct_wox_kde_relay
	output    bool
	keys      [96]byte
	consumed  bool
	undoCaps  bool
}

// addStandaloneHoldListenerKDE starts forwarding only after KWin has registered
// every replacement device. An unsuccessful registration leaves typing available.
func addStandaloneHoldListenerKDE(key Key, handler RawKeyHandler) (StandaloneHoldSubscription, error) {
	if key != KeyDelete || handler == nil {
		return nil, fmt.Errorf("unsupported KDE standalone hold binding")
	}
	if !kdeHoldActive.CompareAndSwap(false, true) {
		return nil, ErrHotkeyConflict
	}
	wake, err := unix.Eventfd(0, unix.EFD_CLOEXEC|unix.EFD_NONBLOCK)
	if err != nil {
		kdeHoldActive.Store(false)
		return nil, err
	}
	bus, err := dbus.ConnectSessionBus()
	if err != nil {
		_ = unix.Close(wake)
		kdeHoldActive.Store(false)
		return nil, fmt.Errorf("KDE keyboard relay session bus: %w", err)
	}
	code, _ := keyToEvdevKeyCode(key)
	relay := &kdeHoldRelay{code: code, bus: bus, handler: handler, wake: wake, done: make(chan struct{})}
	if err := relay.addDevices(); err != nil || len(relay.devices) == 0 {
		relay.release()
		_ = unix.Close(wake)
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("no readable KDE keyboard supports %s", key.Character())
	}
	go relay.listen()
	return relay, nil
}

// addDevices also discovers keyboards attached after the binding was registered.
func (s *kdeHoldRelay) addDevices() error {
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	var activeDevices []string
	manager := s.bus.Object("org.kde.KWin", "/org/kde/KWin/InputDevice")
	if err := manager.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0,
		"org.kde.KWin.InputDeviceManager", "devicesSysNames").Store(&activeDevices); err != nil {
		return fmt.Errorf("read KWin keyboard devices: %w", err)
	}
	paths, err := kdeKeyboardSources()
	if err != nil {
		return err
	}
	var prepared []*kdeRelayDevice
	defer func() {
		for _, device := range prepared {
			device.close()
		}
	}()
	for _, path := range paths {
		if !slices.Contains(activeDevices, filepath.Base(path)) {
			continue
		}
		if slices.ContainsFunc(s.devices, func(device *kdeRelayDevice) bool { return device.path == path }) {
			continue
		}
		device, err := openKDERelayDevice(path, s.code)
		if err != nil {
			return err
		}
		if device != nil {
			prepared = append(prepared, device)
		}
	}
	// Do not grab one keyboard while waiting for KWin to recognize another clone.
	for _, device := range prepared {
		if err := device.grab(); err != nil {
			return err
		}
	}
	s.devices = append(s.devices, prepared...)
	prepared = nil
	return nil
}

// openKDERelayDevice leaves non-keyboards and devices without the target key alone.
func openKDERelayDevice(path string, code uint16) (*kdeRelayDevice, error) {
	flags := unix.O_NONBLOCK | unix.O_CLOEXEC
	fd, err := unix.Open(path, unix.O_RDWR|flags, 0)
	output := err == nil
	if !output {
		fd, err = unix.Open(path, unix.O_RDONLY|flags, 0)
	}
	if err != nil {
		return nil, err
	}
	var bits [96]byte
	_, _, errno := unix.Syscall(unix.SYS_IOCTL, uintptr(fd), evIOCGBIT(evKeyEventType, len(bits)), uintptr(unsafe.Pointer(&bits[0])))
	if errno != 0 || !kdeRelayKeyDown(bits, code) {
		unix.Close(fd)
		return nil, nil
	}
	device := &kdeRelayDevice{path: path, fd: fd, output: output}
	name := C.CString(kdeRelayName)
	defer C.free(unsafe.Pointer(name))
	clone := int(C.wox_kde_relay_open(C.int(fd), name, &device.virtual))
	if clone < 0 {
		unix.Close(fd)
		return nil, fmt.Errorf("prepare KDE virtual keyboard (/dev/uinput): %w", unix.Errno(-clone))
	}
	device.virtualFD = clone
	eventName, err := uinputEventName(clone)
	if err == nil {
		err = waitForKDEKeyboard(context.Background(), eventName)
	}
	if err != nil {
		device.close()
		return nil, err
	}
	return device, nil
}

// grab avoids switching the source of a key whose press KWin already received.
func (d *kdeRelayDevice) grab() error {
	if err := discardKDERelayInput(d.fd); err != nil {
		return err
	}
	if err := unix.IoctlSetInt(d.fd, kdeEVIOCGrab, 1); err != nil {
		return fmt.Errorf("grab KDE keyboard: %w", err)
	}
	keys, err := readEvdevKeyState(d.fd)
	if err != nil || slices.ContainsFunc(keys[:], func(bits byte) bool { return bits != 0 }) {
		_ = unix.IoctlSetInt(d.fd, kdeEVIOCGrab, 0)
		return fmt.Errorf("keyboard must be idle to start KDE standalone hold")
	}
	return nil
}

// discardKDERelayInput drops events observed before the device was grabbed.
func discardKDERelayInput(fd int) error {
	var input [32 * inputEventSize]byte
	for {
		n, err := unix.Read(fd, input[:])
		if errors.Is(err, unix.EAGAIN) {
			return nil
		}
		if n == 0 && err == nil {
			return unix.ENODEV
		}
		if err != nil && !errors.Is(err, unix.EINTR) {
			return err
		}
	}
}

func (d *kdeRelayDevice) close() {
	C.wox_kde_relay_close(d.virtual)
	_ = unix.Close(d.fd)
}

func (s *kdeHoldRelay) Close() error {
	s.stop.Do(func() {
		var wake [8]byte
		binary.NativeEndian.PutUint64(wake[:], 1)
		_, _ = unix.Write(s.wake, wake[:])
		<-s.done
		_ = unix.Close(s.wake)
	})
	return nil
}

func (s *kdeHoldRelay) release() {
	for len(s.devices) > 0 {
		s.removeDevice(len(s.devices) - 1)
	}
	_ = s.bus.Close()
	kdeHoldActive.Store(false)
	close(s.done)
}

// listen keeps descriptor ownership on one goroutine and drops a failed relay
// immediately so subsequent keys go directly to KWin again.
func (s *kdeHoldRelay) listen() {
	defer s.release()
	nextScan := time.Now().Add(time.Second)
	for {
		poll := []unix.PollFd{{Fd: int32(s.wake), Events: unix.POLLIN}}
		for _, device := range s.devices {
			poll = append(poll, unix.PollFd{Fd: int32(device.fd), Events: unix.POLLIN}, unix.PollFd{Fd: int32(device.virtualFD), Events: unix.POLLIN})
		}
		_, err := unix.Poll(poll, max(0, int(time.Until(nextScan).Milliseconds())))
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil || poll[0].Revents != 0 {
			return
		}
		for index := len(s.devices) - 1; index >= 0; index-- {
			device := s.devices[index]
			input, output := poll[1+2*index].Revents, poll[2+2*index].Revents
			if input == 0 && output == 0 {
				continue
			}
			if (input|output)&(unix.POLLHUP|unix.POLLERR|unix.POLLNVAL) != 0 ||
				(input != 0 && !s.forwardInput(device)) || (output != 0 && !device.forwardOutput()) {
				util.GetLogger().Debug(util.NewTraceContext(), "[hotkey] KDE keyboard relay lost its device")
				s.removeDevice(index)
			}
		}
		if !time.Now().Before(nextScan) {
			_ = s.addDevices()
			nextScan = time.Now().Add(time.Second)
		}
	}
}

// removeDevice cancels a gesture before resuming normal input delivery.
func (s *kdeHoldRelay) removeDevice(index int) {
	device := s.devices[index]
	s.tapMu.Lock()
	if s.tapDevice == device {
		s.tapDevice, s.tapWindow = nil, ""
	}
	device.close()
	s.tapMu.Unlock()
	s.devices = slices.Delete(s.devices, index, index+1)
	if s.pressed == device {
		s.pressed = nil
		s.handler(RawKeyEvent{Type: EventTypeKeyDown, Key: KeyUnknown})
		s.handler(RawKeyEvent{Type: EventTypeKeyUp, Key: evdevCodeToKey(s.code)})
	}
}

// forwardInput feeds Wox observers from the captured source and forwards all
// other event records to the clone, preserving the device's event framing.
func (s *kdeHoldRelay) forwardInput(device *kdeRelayDevice) bool {
	var input [32 * inputEventSize]byte
	n, err := unix.Read(device.fd, input[:])
	if errors.Is(err, unix.EINTR) || errors.Is(err, unix.EAGAIN) {
		return true
	}
	if err != nil || n == 0 || n%inputEventSize != 0 {
		return false
	}
	for offset := 0; offset < n; offset += inputEventSize {
		event := input[offset : offset+inputEventSize]
		eventType := binary.NativeEndian.Uint16(event[16:18])
		code := binary.NativeEndian.Uint16(event[18:20])
		value := binary.NativeEndian.Uint32(event[20:24])
		if eventType == 0 && code == kdeSynDropped {
			return false
		}
		if eventType == evKeyEventType && s.consumeKey(device, code, value) {
			continue
		}
		written, err := unix.Write(device.virtualFD, event)
		if err != nil || written != inputEventSize {
			return false
		}
		if eventType == 0 && code == 0 && device.undoCaps {
			device.undoCaps = false
			capsCode, _ := keyToEvdevKeyCode(KeyCapsLock)
			if err := writeKDERelayTap(device.virtualFD, capsCode); err != nil {
				return false
			}
		}
	}
	return true
}

// forwardOutput relays keyboard LED changes to the physical device when writable.
func (d *kdeRelayDevice) forwardOutput() bool {
	var output [16 * inputEventSize]byte
	n, err := unix.Read(d.virtualFD, output[:])
	if errors.Is(err, unix.EAGAIN) || errors.Is(err, unix.EINTR) {
		return true
	}
	if err != nil || n == 0 {
		return false
	}
	if d.output {
		_, _ = unix.Write(d.fd, output[:n])
	}
	return true
}

// consumeKey holds exactly the accepted key sequence, including its repeats and
// release. Track physical modifiers even when they arrive on a second keyboard.
func (s *kdeHoldRelay) consumeKey(d *kdeRelayDevice, code uint16, value uint32) bool {
	if value > 1 {
		return code == s.code && d.consumed
	}
	key := evdevCodeToKey(code)
	event := RawKeyEvent{Type: EventTypeKeyDown, Key: key, Character: key.Character(), NativeKeyCode: uint32(code)}
	if value == 0 {
		event.Type = EventTypeKeyUp
		if key == KeyCapsLock {
			// Keep the release and the undo tap ordered on the same virtual device.
			event.UndoCapsLockToggle = func() { d.undoCaps = true }
		}
	}
	if code < uint16(len(d.keys)*8) {
		mask := byte(1 << (code % 8))
		d.keys[code/8] &^= mask
		if value == 1 {
			d.keys[code/8] |= mask
		}
	}
	if key != KeyUnknown {
		for _, observer := range kdeRelayObservers.FilterList(func(_ *kdeRawSubscription, _ RawKeyHandler) bool { return true }) {
			observer(event)
		}
	}
	if code != s.code {
		if s.pressed != nil && value == 1 {
			s.handler(event)
		}
		return false
	}
	if value == 0 {
		consumed := d.consumed
		d.consumed = false
		if s.pressed == d {
			s.handler(event)
			s.pressed = nil
			s.tapMu.Lock()
			s.tapDevice, s.tapWindow = nil, ""
			s.tapMu.Unlock()
		}
		return consumed
	}
	if d.consumed || s.modifiersPressed() {
		return d.consumed
	}
	if !s.unlocked() {
		return false
	}
	if s.pressed != nil {
		d.consumed = true
		return true
	}
	_, focused, _ := window.GetActiveWindowIdentity(context.Background())
	s.tapMu.Lock()
	s.tapDevice, s.tapWindow = d, focused
	s.tapMu.Unlock()
	d.consumed = s.handler(event)
	if d.consumed {
		s.pressed = d
	}
	return d.consumed
}

// modifiersPressed includes a physical Caps Lock press, which Wox also uses in chords.
func (s *kdeHoldRelay) modifiersPressed() bool {
	modifiers := [...]uint16{29, 97, 42, 54, 56, 100, 125, 126, 58}
	for _, device := range s.devices {
		for _, code := range modifiers {
			if kdeRelayKeyDown(device.keys, code) {
				return true
			}
		}
	}
	return false
}

func kdeRelayKeyDown(bits [96]byte, code uint16) bool {
	return bits[code/8]&(1<<(code%8)) != 0
}

// unlocked lets the lock screen receive Delete directly through the relay.
func (s *kdeHoldRelay) unlocked() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	var locked bool
	err := s.bus.Object("org.freedesktop.ScreenSaver", "/ScreenSaver").CallWithContext(ctx,
		"org.freedesktop.ScreenSaver.GetActive", 0).Store(&locked)
	return err == nil && !locked
}

// ReplayTap checks the exact KWin window before emitting the withheld key pair.
func (s *kdeHoldRelay) ReplayTap(code uint32) error {
	s.tapMu.Lock()
	defer s.tapMu.Unlock()
	if s.tapDevice == nil || s.tapWindow == "" || code != uint32(s.code) || !s.unlocked() {
		return nil
	}
	_, focused, _ := window.GetActiveWindowIdentity(context.Background())
	if focused != s.tapWindow {
		return nil
	}
	return writeKDERelayTap(s.tapDevice.virtualFD, s.code)
}

// writeKDERelayTap emits a complete press and release on the replacement device.
func writeKDERelayTap(fd int, code uint16) error {
	for _, value := range []int32{1, 0} {
		if err := writeUinputEvent(fd, evKeyEventType, code, value); err != nil {
			return err
		}
		if err := writeUinputEvent(fd, 0, 0, 0); err != nil {
			return err
		}
	}
	return nil
}
