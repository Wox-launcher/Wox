#import <Foundation/Foundation.h>
#import <AVFoundation/AVFoundation.h>
#import <CoreMedia/CoreMedia.h>
#import <AudioToolbox/AudioToolbox.h>
#import <os/lock.h>
#include <math.h>
#include <string.h>
#include "audio_darwin.h"
#include "video_frame.h"

extern void woxDarwinAudioOnState(uint64_t sessionID, int stateCode, char *errMsg);
extern void woxDarwinAudioOnPCM(uint64_t sessionID, float *samples, int count, int sampleRate);

static void copyErr(char *err_buf, int err_len, NSError *err, const char *fallback) {
    if (!err_buf || err_len <= 0) return;
    const char *msg = fallback;
    if (err && err.localizedDescription) {
        msg = err.localizedDescription.UTF8String;
    }
    if (!msg) msg = "audio error";
    snprintf(err_buf, (size_t)err_len, "%s", msg);
}

static NSInteger woxExtractUnderlyingCode(NSError *err) {
    NSError *cur = err;
    for (int depth = 0; cur && depth < 6; depth++) {
        NSInteger code = cur.code;
        if (code == -66681 || code == -11819) {
            return code;
        }
        cur = cur.userInfo[NSUnderlyingErrorKey];
    }
    return err ? err.code : 0;
}

static BOOL woxIsRecoverableDarwinError(NSError *err, BOOL isHTTP) {
    NSError *cur = err;
    for (int depth = 0; cur && depth < 6; depth++) {
        NSInteger code = cur.code;
        if (code == -66681 || code == -11819) {
            return YES;
        }
        if (isHTTP) {
            if ([cur.domain isEqualToString:NSURLErrorDomain]) {
                switch (code) {
                    case NSURLErrorTimedOut:
                    case NSURLErrorCannotFindHost:
                    case NSURLErrorCannotConnectToHost:
                    case NSURLErrorNetworkConnectionLost:
                    case NSURLErrorDNSLookupFailed:
                    case NSURLErrorNotConnectedToInternet:
                    case NSURLErrorBadServerResponse:
                        return YES;
                    default:
                        break;
                }
            }
            if ([cur.domain isEqualToString:@"CoreMediaErrorDomain"]) {
                // -16830: media data not received within timeout (live stream stall);
                // -12939/-12660/-12642/-12889: transient HTTP/HLS stream transport errors.
                if (code == -16830 || code == -12939 || code == -12660 || code == -12642 || code == -12889) {
                    return YES;
                }
            }
        }
        cur = cur.userInfo[NSUnderlyingErrorKey];
    }
    return NO;
}

// Adaptive target buffer ahead of playhead for live HTTP streams:
// start promptly (2.5s), then build deeper cushions (5s -> 8s -> 12s) after stalls to avoid thrashing.
double wox_darwin_live_rebuffer_target_seconds(int stall_streak) {
    if (stall_streak <= 0) return 2.5;
    if (stall_streak == 1) return 5.0;
    if (stall_streak == 2) return 8.0;
    return 12.0;
}

static NSString *woxFormatDarwinError(NSError *err, NSString *fallback) {
    NSInteger code = woxExtractUnderlyingCode(err);
    if (code == -66681) {
        return @"macOS audio output could not start (kAudioQueueErr_CannotStart / -66681); check audio output device and retry";
    }
    if (code == -11819) {
        return @"macOS media services were reset; please retry";
    }
    if (!err || !err.localizedDescription) {
        return fallback ?: @"audio error";
    }
    NSString *desc = err.localizedDescription;
    NSString *reason = err.localizedFailureReason;
    if (reason.length > 0 && ![desc containsString:reason]) {
        return [NSString stringWithFormat:@"%@ (%@)", desc, reason];
    }
    return desc;
}

static void woxEmitStateAsync(uint64_t sessionID, int stateCode, NSString *msg) {
    NSString *copied = [msg copy];
    dispatch_async(dispatch_get_global_queue(QOS_CLASS_USER_INITIATED, 0), ^{
        const char *cstr = copied ? copied.UTF8String : NULL;
        woxDarwinAudioOnState(sessionID, stateCode, (char *)cstr);
        [copied release];
    });
}

// ---------------------------------------------------------------------------
// Short sound effects (AVAudioPlayer)
// ---------------------------------------------------------------------------

@interface WoxEffectDelegate : NSObject <AVAudioPlayerDelegate>
@property (nonatomic, assign) NSMutableSet *activePlayers;
@property (nonatomic, assign) os_unfair_lock *lock;
@end

@implementation WoxEffectDelegate
- (void)audioPlayerDidFinishPlaying:(AVAudioPlayer *)player successfully:(BOOL)flag {
    (void)flag;
    os_unfair_lock_lock(self.lock);
    [self.activePlayers removeObject:player];
    os_unfair_lock_unlock(self.lock);
}

- (void)audioPlayerDecodeErrorDidOccur:(AVAudioPlayer *)player error:(NSError *)error {
    (void)error;
    os_unfair_lock_lock(self.lock);
    [self.activePlayers removeObject:player];
    os_unfair_lock_unlock(self.lock);
}
@end

static os_unfair_lock g_effectLock = OS_UNFAIR_LOCK_INIT;
static NSMutableSet *g_effectPlayers = nil;
static WoxEffectDelegate *g_effectDelegate = nil;

int wox_darwin_play_effect(const char *path, float volume, char *err_buf, int err_len) {
    @autoreleasepool {
        if (!path || path[0] == '\0') {
            copyErr(err_buf, err_len, nil, "audio path is required");
            return -1;
        }
        os_unfair_lock_lock(&g_effectLock);
        if (!g_effectPlayers) {
            g_effectPlayers = [[NSMutableSet alloc] init];
            g_effectDelegate = [[WoxEffectDelegate alloc] init];
            g_effectDelegate.activePlayers = g_effectPlayers;
            g_effectDelegate.lock = &g_effectLock;
        }
        os_unfair_lock_unlock(&g_effectLock);

        NSURL *url = [NSURL fileURLWithPath:[NSString stringWithUTF8String:path]];
        NSError *err = nil;
        AVAudioPlayer *player = [[AVAudioPlayer alloc] initWithContentsOfURL:url error:&err];
        if (!player) {
            copyErr(err_buf, err_len, err, "failed to load audio file");
            return -1;
        }
        player.volume = volume < 0.0f ? 0.0f : (volume > 1.0f ? 1.0f : volume);
        player.delegate = g_effectDelegate;
        if (![player prepareToPlay] || ![player play]) {
            [player release];
            copyErr(err_buf, err_len, nil, "failed to start audio playback");
            return -1;
        }
        os_unfair_lock_lock(&g_effectLock);
        [g_effectPlayers addObject:player];
        os_unfair_lock_unlock(&g_effectLock);
        [player release];
        return 0;
    }
}

// ---------------------------------------------------------------------------
// Streaming / Media playback (AVPlayer + MTAudioProcessingTap)
// ---------------------------------------------------------------------------

#define WOX_PCM_BUF_LEN 1024

typedef struct {
    uint64_t sessionID;
    os_unfair_lock pcmLock;
    float pcm[WOX_PCM_BUF_LEN];
    int pcmCount;
    int sampleRate;
    int closed;
} WoxTapContext;

static void tapInit(MTAudioProcessingTapRef tap, void *clientInfo, void **tapStorageOut) {
    (void)tap;
    *tapStorageOut = clientInfo;
}

static void tapFinalize(MTAudioProcessingTapRef tap) {
    WoxTapContext *ctx = (WoxTapContext *)MTAudioProcessingTapGetStorage(tap);
    if (ctx) {
        free(ctx);
    }
}

static void tapPrepare(MTAudioProcessingTapRef tap, CMItemCount maxFrames, const AudioStreamBasicDescription *processingFormat) {
    (void)maxFrames;
    WoxTapContext *ctx = (WoxTapContext *)MTAudioProcessingTapGetStorage(tap);
    if (ctx && processingFormat && processingFormat->mSampleRate > 0) {
        os_unfair_lock_lock(&ctx->pcmLock);
        ctx->sampleRate = (int)processingFormat->mSampleRate;
        os_unfair_lock_unlock(&ctx->pcmLock);
    }
}

static void tapUnprepare(MTAudioProcessingTapRef tap) {
    (void)tap;
}

static void tapProcess(
    MTAudioProcessingTapRef tap,
    CMItemCount numberFrames,
    MTAudioProcessingTapFlags flags,
    AudioBufferList *bufferListInOut,
    CMItemCount *numberFramesOut,
    MTAudioProcessingTapFlags *flagsOut
) {
    (void)flags;
    OSStatus status = MTAudioProcessingTapGetSourceAudio(tap, numberFrames, bufferListInOut, flagsOut, NULL, numberFramesOut);
    if (status != noErr || *numberFramesOut <= 0 || bufferListInOut->mNumberBuffers == 0) {
        return;
    }
    WoxTapContext *ctx = (WoxTapContext *)MTAudioProcessingTapGetStorage(tap);
    if (!ctx || ctx->closed) {
        return;
    }
    AudioBuffer buf0 = bufferListInOut->mBuffers[0];
    if (!buf0.mData || buf0.mDataByteSize < sizeof(float)) {
        return;
    }
    float *samples = (float *)buf0.mData;
    int available = (int)(buf0.mDataByteSize / sizeof(float));
    int channels = buf0.mNumberChannels > 0 ? (int)buf0.mNumberChannels : 1;
    int frames = available / channels;
    if (frames > (int)*numberFramesOut) {
        frames = (int)*numberFramesOut;
    }
    if (frames <= 0) {
        return;
    }
    if (!os_unfair_lock_trylock(&ctx->pcmLock)) {
        return;
    }
    int copyCount = frames > WOX_PCM_BUF_LEN ? WOX_PCM_BUF_LEN : frames;
    int startFrame = frames - copyCount;
    for (int i = 0; i < copyCount; i++) {
        ctx->pcm[i] = samples[(startFrame + i) * channels];
    }
    ctx->pcmCount = copyCount;
    os_unfair_lock_unlock(&ctx->pcmLock);
}

@interface WoxDarwinMediaSession : NSObject
@property (nonatomic, assign) uint64_t sessionID;
@property (nonatomic, retain) NSURL *sourceURL;
@property (nonatomic, assign) BOOL isHTTP;
@property (nonatomic, assign) float volume;
@property (nonatomic, assign) BOOL loop;
@property (nonatomic, assign) float crossfadeSeconds;
@property (nonatomic, assign) int spectrumBands;
@property (nonatomic, assign) int retryCount;
@property (nonatomic, assign) uint64_t retryGeneration;
@property (nonatomic, assign) BOOL hasPlayed;
@property (nonatomic, assign) CFAbsoluteTime playingSince;
@property (nonatomic, assign) double stablePlaySeconds;
@property (nonatomic, assign) CFAbsoluteTime lastPlayingTime;
@property (nonatomic, assign) dispatch_source_t stallTimer;
@property (nonatomic, assign) double stallWatchAhead;
@property (nonatomic, assign) CFAbsoluteTime stallWatchStartedAt;
@property (nonatomic, assign) BOOL rebuffering;
@property (nonatomic, assign) int stallStreak;
@property (nonatomic, assign) double rebufferTargetSeconds;
@property (nonatomic, assign) CFAbsoluteTime rebufferStartedAt;
@property (nonatomic, assign) double lastBufferAhead;
@property (nonatomic, assign) CFAbsoluteTime lastBufferProgressAt;
@property (nonatomic, assign) dispatch_source_t rebufferTimer;
@property (nonatomic, assign) BOOL pausedByUser;
@property (nonatomic, assign) BOOL stopped;
@property (nonatomic, assign) BOOL observersAttached;
@property (nonatomic, assign) BOOL useAudioPlayer;
@property (nonatomic, retain) AVAudioPlayer *audioPrimary;
@property (nonatomic, retain) AVAudioPlayer *audioSecondary;
@property (nonatomic, assign) dispatch_source_t loopTimer;
@property (nonatomic, assign) BOOL crossfadeActive;
@property (nonatomic, assign) double effectiveFade;
@property (nonatomic, assign) double crossfadeElapsed;
@property (nonatomic, assign) CFAbsoluteTime crossfadeLastTick;
@property (nonatomic, retain) AVPlayer *player;
@property (nonatomic, assign) BOOL video;
@property (nonatomic, retain) AVPlayerItemVideoOutput *videoOutput;
@property (nonatomic, retain) AVPlayerLooper *looper;
@property (nonatomic, retain) AVPlayerItem *item;
@property (nonatomic, assign) WoxTapContext *tapCtx;
@property (nonatomic, assign) dispatch_queue_t controlQueue;
@property (nonatomic, assign) dispatch_source_t spectrumTimer;
@property (nonatomic, assign) dispatch_queue_t spectrumQueue;
@end

static void *kItemStatusCtx = &kItemStatusCtx;
static void *kPlayerTimeControlCtx = &kPlayerTimeControlCtx;

@implementation WoxDarwinMediaSession

- (void)dealloc {
    [_sourceURL release];
    [_audioPrimary release];
    [_audioSecondary release];
    [_looper release];
    [_videoOutput release];
    [_player release];
    [_item release];
    if (_loopTimer) {
        dispatch_source_cancel(_loopTimer);
        dispatch_release(_loopTimer);
        _loopTimer = NULL;
    }
    if (_stallTimer) {
        dispatch_source_cancel(_stallTimer);
        dispatch_release(_stallTimer);
        _stallTimer = NULL;
    }
    if (_rebufferTimer) {
        dispatch_source_cancel(_rebufferTimer);
        dispatch_release(_rebufferTimer);
        _rebufferTimer = NULL;
    }
    if (_controlQueue) {
        dispatch_release(_controlQueue);
        _controlQueue = NULL;
    }
    [super dealloc];
}

- (void)cancelLoopTimerLocked {
    if (self.loopTimer) {
        dispatch_source_cancel(self.loopTimer);
        dispatch_release(self.loopTimer);
        self.loopTimer = NULL;
    }
}

- (void)cancelStallTimerLocked {
    if (self.stallTimer) {
        dispatch_source_cancel(self.stallTimer);
        dispatch_release(self.stallTimer);
        self.stallTimer = NULL;
    }
}

- (void)cancelRebufferTimerLocked {
    if (self.rebufferTimer) {
        dispatch_source_cancel(self.rebufferTimer);
        dispatch_release(self.rebufferTimer);
        self.rebufferTimer = NULL;
    }
}

- (double)bufferedAheadSecondsLocked {
    if (!self.player || !self.item) return 0.0;
    CMTime cur = self.player.currentTime;
    double curSec = CMTIME_IS_NUMERIC(cur) ? CMTimeGetSeconds(cur) : 0.0;
    if (!isfinite(curSec) || curSec < 0.0) curSec = 0.0;
    double bestAhead = 0.0;
    for (NSValue *val in self.item.loadedTimeRanges) {
        CMTimeRange range = [val CMTimeRangeValue];
        CMTime endTime = CMTimeAdd(range.start, range.duration);
        if (!CMTIME_IS_NUMERIC(endTime)) continue;
        double endSec = CMTimeGetSeconds(endTime);
        if (isfinite(endSec)) {
            double ahead = endSec - curSec;
            if (ahead > bestAhead) {
                bestAhead = ahead;
            }
        }
    }
    return bestAhead;
}

// Hold live HTTP playback paused while AVPlayer + streamRelay accumulate a target cushion ahead of playhead.
- (void)beginRebufferLocked:(double)targetSec {
    if (self.stopped || self.pausedByUser || !self.player || !self.item || !self.isHTTP) {
        return;
    }
    if (self.rebuffering) {
        if (targetSec > self.rebufferTargetSeconds) {
            self.rebufferTargetSeconds = targetSec;
        }
        return;
    }
    [self cancelStallTimerLocked];
    self.rebuffering = YES;
    self.rebufferTargetSeconds = targetSec;
    self.rebufferStartedAt = CFAbsoluteTimeGetCurrent();
    self.lastBufferAhead = [self bufferedAheadSecondsLocked];
    self.lastBufferProgressAt = self.rebufferStartedAt;
    self.item.preferredForwardBufferDuration = fmax(self.item.preferredForwardBufferDuration, targetSec + 4.0);
    self.item.canUseNetworkResourcesForLiveStreamingWhilePaused = YES;
    [self.player pause];
    woxEmitStateAsync(self.sessionID, WOX_AUDIO_STATE_CONNECTING, nil);

    dispatch_source_t timer = dispatch_source_create(DISPATCH_SOURCE_TYPE_TIMER, 0, 0, self.controlQueue);
    dispatch_source_set_timer(timer, dispatch_time(DISPATCH_TIME_NOW, 250 * NSEC_PER_MSEC), 250 * NSEC_PER_MSEC, 50 * NSEC_PER_MSEC);
    WoxDarwinMediaSession *weakSelf = self;
    dispatch_source_set_event_handler(timer, ^{
        [weakSelf stepRebufferLocked];
    });
    self.rebufferTimer = timer;
    dispatch_resume(timer);
}

- (void)stepRebufferLocked {
    if (self.stopped || self.pausedByUser || !self.rebuffering || !self.player || !self.item) {
        [self cancelRebufferTimerLocked];
        self.rebuffering = NO;
        return;
    }
    double ahead = [self bufferedAheadSecondsLocked];
    CFAbsoluteTime now = CFAbsoluteTimeGetCurrent();
    if (ahead > self.lastBufferAhead + 0.15) {
        self.lastBufferAhead = ahead;
        self.lastBufferProgressAt = now;
    }
    BOOL reachedTarget = ahead >= self.rebufferTargetSeconds;
    // If AVPlayer caps its internal buffer below our target (e.g. ~6s plateau), resume instead of stalling forever.
    BOOL plateauedWithCushion = ahead >= 2.0 && (now - self.lastBufferProgressAt) >= 4.0;
    BOOL maxWaitWithCushion = (now - self.rebufferStartedAt) >= 20.0 && ahead >= 1.5;
    if (reachedTarget || plateauedWithCushion || maxWaitWithCushion) {
        self.rebuffering = NO;
        [self cancelRebufferTimerLocked];
        [self.player play];
        [self armStallTimerLocked:10.0];
        return;
    }
    if ((now - self.lastBufferProgressAt) >= 10.0 || (now - self.rebufferStartedAt) >= 20.0) {
        self.rebuffering = NO;
        [self cancelRebufferTimerLocked];
        if (![self scheduleReconnectLocked]) {
            [self teardownPlayerLocked];
            woxEmitStateAsync(self.sessionID, WOX_AUDIO_STATE_ERROR, @"stream stalled");
        }
    }
}

- (void)handleLiveStallLocked {
    if (self.stopped || self.pausedByUser || !self.isHTTP || self.rebuffering) {
        return;
    }
    double uninterrupted = self.playingSince > 0 ? (CFAbsoluteTimeGetCurrent() - self.playingSince) : 0.0;
    [self recordPlayingElapsedLocked];
    if (uninterrupted >= 60.0) {
        self.stallStreak = 0;
    }
    self.stallStreak++;
    [self beginRebufferLocked:wox_darwin_live_rebuffer_target_seconds(self.stallStreak)];
}

- (void)recordPlayingElapsedLocked {
    if (self.playingSince > 0) {
        double elapsed = CFAbsoluteTimeGetCurrent() - self.playingSince;
        if (elapsed > 0) {
            self.stablePlaySeconds += elapsed;
        }
        self.playingSince = 0;
    }
}

- (BOOL)isLiveHTTPStreamLocked {
    if (!self.isHTTP || !self.item) return NO;
    CMTime dur = self.item.duration;
    if (CMTIME_IS_INDEFINITE(dur) || !CMTIME_IS_NUMERIC(dur)) {
        return YES;
    }
    double sec = CMTimeGetSeconds(dur);
    return !isfinite(sec) || sec <= 0.0;
}

// Reconnect live HTTP streams that stall silently on a dead upstream edge before CoreMedia aborts.
// If bufferedAhead is actively growing, allow buffering to finish instead of killing a healthy stream.
- (void)armStallTimerLocked:(double)timeoutSec {
    if (self.stopped || self.pausedByUser || !self.isHTTP || self.stallTimer) {
        return;
    }
    self.stallWatchAhead = [self bufferedAheadSecondsLocked];
    self.stallWatchStartedAt = CFAbsoluteTimeGetCurrent();
    dispatch_source_t timer = dispatch_source_create(DISPATCH_SOURCE_TYPE_TIMER, 0, 0, self.controlQueue);
    uint64_t delayNs = (uint64_t)(timeoutSec * (double)NSEC_PER_SEC);
    dispatch_source_set_timer(timer, dispatch_time(DISPATCH_TIME_NOW, (int64_t)delayNs), DISPATCH_TIME_FOREVER, 250 * NSEC_PER_MSEC);
    WoxDarwinMediaSession *weakSelf = self;
    dispatch_source_set_event_handler(timer, ^{
        [weakSelf cancelStallTimerLocked];
        if (weakSelf.stopped || weakSelf.pausedByUser || !weakSelf.player) {
            return;
        }
        if (weakSelf.player.timeControlStatus == AVPlayerTimeControlStatusPlaying) {
            return;
        }
        if (weakSelf.hasPlayed && ![weakSelf isLiveHTTPStreamLocked]) {
            return;
        }
        double ahead = [weakSelf bufferedAheadSecondsLocked];
        double totalWait = CFAbsoluteTimeGetCurrent() - weakSelf.stallWatchStartedAt;
        if (ahead > weakSelf.stallWatchAhead + 0.25 && totalWait < 35.0) {
            weakSelf.stallWatchAhead = ahead;
            // Buffer is still actively filling; give it another window instead of restarting from zero.
            dispatch_source_t nextTimer = dispatch_source_create(DISPATCH_SOURCE_TYPE_TIMER, 0, 0, weakSelf.controlQueue);
            dispatch_source_set_timer(nextTimer, dispatch_time(DISPATCH_TIME_NOW, (int64_t)(10.0 * (double)NSEC_PER_SEC)), DISPATCH_TIME_FOREVER, 250 * NSEC_PER_MSEC);
            dispatch_source_set_event_handler(nextTimer, ^{
                [weakSelf cancelStallTimerLocked];
                if (weakSelf.stopped || weakSelf.pausedByUser || !weakSelf.player || weakSelf.player.timeControlStatus == AVPlayerTimeControlStatusPlaying) {
                    return;
                }
                if (![weakSelf scheduleReconnectLocked]) {
                    [weakSelf teardownPlayerLocked];
                    woxEmitStateAsync(weakSelf.sessionID, WOX_AUDIO_STATE_ERROR, @"stream stalled");
                }
            });
            weakSelf.stallTimer = nextTimer;
            dispatch_resume(nextTimer);
            return;
        }
        if (![weakSelf scheduleReconnectLocked]) {
            [weakSelf teardownPlayerLocked];
            woxEmitStateAsync(weakSelf.sessionID, WOX_AUDIO_STATE_ERROR, @"stream stalled");
        }
    });
    self.stallTimer = timer;
    dispatch_resume(timer);
}

- (void)teardownPlayerLocked {
    [self cancelLoopTimerLocked];
    [self cancelStallTimerLocked];
    [self cancelRebufferTimerLocked];
    self.rebuffering = NO;
    self.retryGeneration++;
    self.playingSince = 0;
    self.crossfadeActive = NO;
    self.useAudioPlayer = NO;
    if (self.audioPrimary) {
        [self.audioPrimary stop];
        self.audioPrimary = nil;
    }
    if (self.audioSecondary) {
        [self.audioSecondary stop];
        self.audioSecondary = nil;
    }
    if (self.looper) {
        [self.looper disableLooping];
        self.looper = nil;
    }
    if (self.tapCtx) {
        self.tapCtx->closed = 1;
        self.tapCtx = NULL; // Owned and freed by MTAudioProcessingTap finalize.
    }
    if (self.spectrumTimer) {
        dispatch_source_cancel(self.spectrumTimer);
        dispatch_release(self.spectrumTimer);
        self.spectrumTimer = NULL;
    }
    if (self.spectrumQueue) {
        dispatch_release(self.spectrumQueue);
        self.spectrumQueue = NULL;
    }
    if (self.observersAttached) {
        self.observersAttached = NO;
        [[NSNotificationCenter defaultCenter] removeObserver:self];
        @try {
            [self.item removeObserver:self forKeyPath:@"status" context:kItemStatusCtx];
            [self.player removeObserver:self forKeyPath:@"timeControlStatus" context:kPlayerTimeControlCtx];
        } @catch (NSException *ex) {
            (void)ex;
        }
    }
    if (self.item) {
        self.item.audioMix = nil;
    }
    if (self.player) {
        [self.player pause];
        [self.player replaceCurrentItemWithPlayerItem:nil];
    }
    self.videoOutput = nil;
    self.player = nil;
    self.item = nil;
}

- (void)attachTapLocked:(AVPlayerItem *)playerItem track:(AVAssetTrack *)audioTrack bands:(int)bands {
    if (self.stopped || self.item != playerItem || !audioTrack || bands <= 0) {
        return;
    }

    WoxTapContext *tapCtx = (WoxTapContext *)calloc(1, sizeof(WoxTapContext));
    tapCtx->sessionID = self.sessionID;
    tapCtx->pcmLock = OS_UNFAIR_LOCK_INIT;
    tapCtx->sampleRate = 44100;
    self.tapCtx = tapCtx;

    MTAudioProcessingTapCallbacks callbacks;
    callbacks.version = kMTAudioProcessingTapCallbacksVersion_0;
    callbacks.clientInfo = tapCtx;
    callbacks.init = tapInit;
    callbacks.finalize = tapFinalize;
    callbacks.prepare = tapPrepare;
    callbacks.unprepare = tapUnprepare;
    callbacks.process = tapProcess;

    MTAudioProcessingTapRef tap = NULL;
    if (MTAudioProcessingTapCreate(kCFAllocatorDefault, &callbacks, kMTAudioProcessingTapCreationFlag_PostEffects, &tap) != noErr || !tap) {
        free(tapCtx);
        self.tapCtx = NULL;
        return;
    }

    AVMutableAudioMix *audioMix = [AVMutableAudioMix audioMix];
    AVMutableAudioMixInputParameters *params = [AVMutableAudioMixInputParameters audioMixInputParametersWithTrack:audioTrack];
    params.audioTapProcessor = tap;
    audioMix.inputParameters = @[params];
    playerItem.audioMix = audioMix;
    CFRelease(tap);

    self.spectrumQueue = dispatch_queue_create("com.wox.audio.spectrum", DISPATCH_QUEUE_SERIAL);
    dispatch_source_t timer = dispatch_source_create(DISPATCH_SOURCE_TYPE_TIMER, 0, 0, self.spectrumQueue);
    dispatch_source_set_timer(timer, dispatch_time(DISPATCH_TIME_NOW, 80 * NSEC_PER_MSEC), 80 * NSEC_PER_MSEC, 15 * NSEC_PER_MSEC);
    WoxDarwinMediaSession *weakSelf = self;
    dispatch_source_set_event_handler(timer, ^{
        WoxTapContext *ctx = weakSelf.tapCtx;
        if (!ctx || ctx->closed || weakSelf.stopped) return;
        float buf[WOX_PCM_BUF_LEN];
        int count = 0;
        int sr = 44100;
        os_unfair_lock_lock(&ctx->pcmLock);
        count = ctx->pcmCount;
        sr = ctx->sampleRate;
        if (count > 0) {
            memcpy(buf, ctx->pcm, (size_t)count * sizeof(float));
            ctx->pcmCount = 0;
        }
        os_unfair_lock_unlock(&ctx->pcmLock);
        if (count > 0) {
            woxDarwinAudioOnPCM(ctx->sessionID, buf, count, sr);
        }
    });
    self.spectrumTimer = timer;
    dispatch_resume(timer);
}

- (void)scheduleLoopLeadInLocked:(double)delaySec {
    [self cancelLoopTimerLocked];
    if (self.stopped || self.pausedByUser || !self.useAudioPlayer || !self.audioSecondary) {
        return;
    }
    double clampedDelay = delaySec < 0.05 ? 0.05 : delaySec;
    dispatch_source_t timer = dispatch_source_create(DISPATCH_SOURCE_TYPE_TIMER, 0, 0, self.controlQueue);
    uint64_t delayNs = (uint64_t)(clampedDelay * (double)NSEC_PER_SEC);
    dispatch_source_set_timer(timer, dispatch_time(DISPATCH_TIME_NOW, (int64_t)delayNs), DISPATCH_TIME_FOREVER, 15 * NSEC_PER_MSEC);
    WoxDarwinMediaSession *weakSelf = self;
    dispatch_source_set_event_handler(timer, ^{
        [weakSelf beginCrossfadeLocked];
    });
    self.loopTimer = timer;
    dispatch_resume(timer);
}

- (void)scheduleCrossfadeTickLocked {
    [self cancelLoopTimerLocked];
    if (self.stopped || self.pausedByUser || !self.useAudioPlayer || !self.crossfadeActive) {
        return;
    }
    dispatch_source_t timer = dispatch_source_create(DISPATCH_SOURCE_TYPE_TIMER, 0, 0, self.controlQueue);
    dispatch_source_set_timer(timer, dispatch_time(DISPATCH_TIME_NOW, 25 * NSEC_PER_MSEC), 25 * NSEC_PER_MSEC, 5 * NSEC_PER_MSEC);
    WoxDarwinMediaSession *weakSelf = self;
    dispatch_source_set_event_handler(timer, ^{
        [weakSelf stepCrossfadeLocked];
    });
    self.loopTimer = timer;
    dispatch_resume(timer);
}

- (void)beginCrossfadeLocked {
    if (self.stopped || self.pausedByUser || !self.useAudioPlayer || !self.audioPrimary || !self.audioSecondary) {
        return;
    }
    double dur = self.audioPrimary.duration;
    double rem = dur - self.audioPrimary.currentTime;
    if (rem > self.effectiveFade + 0.05) {
        [self scheduleLoopLeadInLocked:(rem - self.effectiveFade)];
        return;
    }

    self.audioSecondary.currentTime = 0;
    self.audioSecondary.volume = 0.0f;
    [self.audioSecondary play];

    self.crossfadeActive = YES;
    self.crossfadeElapsed = 0.0;
    self.crossfadeLastTick = CFAbsoluteTimeGetCurrent();
    [self scheduleCrossfadeTickLocked];
}

- (void)applyCrossfadeVolumesLocked {
    if (!self.useAudioPlayer || !self.audioPrimary) return;
    if (!self.crossfadeActive || !self.audioSecondary) {
        self.audioPrimary.volume = self.volume;
        return;
    }
    double p = self.effectiveFade > 0.0 ? fmin(1.0, self.crossfadeElapsed / self.effectiveFade) : 1.0;
    float outGain = cosf((float)(p * M_PI_2));
    float inGain = sinf((float)(p * M_PI_2));
    self.audioPrimary.volume = self.volume * outGain;
    self.audioSecondary.volume = self.volume * inGain;
}

- (void)stepCrossfadeLocked {
    if (self.stopped || self.pausedByUser || !self.useAudioPlayer || !self.crossfadeActive || !self.audioPrimary || !self.audioSecondary) {
        return;
    }
    CFAbsoluteTime now = CFAbsoluteTimeGetCurrent();
    double dt = now - self.crossfadeLastTick;
    self.crossfadeLastTick = now;
    if (dt > 0.0) {
        self.crossfadeElapsed += dt;
    }
    double p = self.effectiveFade > 0.0 ? fmin(1.0, self.crossfadeElapsed / self.effectiveFade) : 1.0;
    if (p < 1.0 && self.audioPrimary.isPlaying) {
        [self applyCrossfadeVolumesLocked];
        return;
    }

    // Complete handoff: stop outgoing player, reset it for the next cycle, and promote secondary.
    [self cancelLoopTimerLocked];
    [self.audioPrimary stop];
    self.audioPrimary.currentTime = 0;
    [self.audioPrimary prepareToPlay];
    self.audioPrimary.volume = 0.0f;

    self.audioSecondary.volume = self.volume;
    AVAudioPlayer *finished = [self.audioPrimary retain];
    self.audioPrimary = self.audioSecondary;
    self.audioSecondary = finished;
    [finished release];

    self.crossfadeActive = NO;
    self.crossfadeElapsed = 0.0;
    double nextLead = self.audioPrimary.duration - self.audioPrimary.currentTime - self.effectiveFade;
    [self scheduleLoopLeadInLocked:nextLead];
}

- (BOOL)startAudioPlayerLocked {
    if (self.stopped || !self.sourceURL) return NO;
    NSError *err = nil;
    AVAudioPlayer *primary = [[AVAudioPlayer alloc] initWithContentsOfURL:self.sourceURL error:&err];
    if (!primary) {
        return NO;
    }
    [primary prepareToPlay];
    double dur = primary.duration;
    if (dur <= 0.0) {
        [primary release];
        return NO;
    }

    if (self.crossfadeSeconds > 0.0f && dur > 1.0) {
        double fade = fmin((double)self.crossfadeSeconds, dur * 0.25);
        if (fade < 0.15) fade = 0.15;
        if (fade > 2.0) fade = 2.0;

        AVAudioPlayer *secondary = [[AVAudioPlayer alloc] initWithContentsOfURL:self.sourceURL error:&err];
        if (secondary) {
            [secondary prepareToPlay];
            primary.numberOfLoops = 0;
            secondary.numberOfLoops = 0;
            primary.volume = self.volume;
            secondary.volume = 0.0f;
            self.audioPrimary = primary;
            [primary release];
            self.audioSecondary = secondary;
            [secondary release];
            self.useAudioPlayer = YES;
            self.effectiveFade = fade;
            self.crossfadeActive = NO;
            self.crossfadeElapsed = 0.0;

            if (!self.pausedByUser) {
                [self.audioPrimary play];
                self.lastPlayingTime = CFAbsoluteTimeGetCurrent();
                woxEmitStateAsync(self.sessionID, WOX_AUDIO_STATE_PLAYING, nil);
                [self scheduleLoopLeadInLocked:(dur - fade)];
            }
            return YES;
        }
    }

    // Gapless hardware loop without overlap (used for media single-track loop or very short files).
    primary.numberOfLoops = -1;
    primary.volume = self.volume;
    self.audioPrimary = primary;
    [primary release];
    self.audioSecondary = nil;
    self.useAudioPlayer = YES;
    self.crossfadeActive = NO;
    if (!self.pausedByUser) {
        [self.audioPrimary play];
        self.lastPlayingTime = CFAbsoluteTimeGetCurrent();
        woxEmitStateAsync(self.sessionID, WOX_AUDIO_STATE_PLAYING, nil);
    }
    return YES;
}

- (void)startPlayerLocked {
    if (self.stopped || !self.sourceURL) return;
    [self teardownPlayerLocked];

    if (self.loop && !self.isHTTP && self.spectrumBands == 0) {
        if ([self startAudioPlayerLocked]) {
            return;
        }
    }

    AVURLAsset *asset = [AVURLAsset URLAssetWithURL:self.sourceURL options:nil];
    AVPlayerItem *item = [AVPlayerItem playerItemWithAsset:asset];
    if (self.isHTTP) {
        // Start with a moderate forward buffer so initial playback starts quickly;
        // if the network stalls, handleLiveStallLocked raises this progressively (8s -> 12s -> 16s).
        double initialTarget = wox_darwin_live_rebuffer_target_seconds(self.stallStreak);
        item.preferredForwardBufferDuration = fmax(4.0, initialTarget + 4.0);
        item.canUseNetworkResourcesForLiveStreamingWhilePaused = !self.pausedByUser;
    }
    if (self.video) {
        NSDictionary *attrs = @{(id)kCVPixelBufferPixelFormatTypeKey: @(kCVPixelFormatType_32BGRA)};
        self.videoOutput = [[[AVPlayerItemVideoOutput alloc] initWithPixelBufferAttributes:attrs] autorelease];
        [item addOutput:self.videoOutput];
    }
    AVPlayer *player = nil;
    if (self.loop && !self.isHTTP) {
        AVQueuePlayer *qPlayer = [AVQueuePlayer queuePlayerWithItems:@[]];
        self.looper = [AVPlayerLooper playerLooperWithPlayer:qPlayer templateItem:item];
        player = qPlayer;
    } else {
        player = [AVPlayer playerWithPlayerItem:item];
    }
    player.volume = self.volume;
    player.automaticallyWaitsToMinimizeStalling = YES;

    self.player = player;
    self.item = item;

    [item addObserver:self forKeyPath:@"status" options:NSKeyValueObservingOptionNew context:kItemStatusCtx];
    [player addObserver:self forKeyPath:@"timeControlStatus" options:NSKeyValueObservingOptionNew context:kPlayerTimeControlCtx];
    self.observersAttached = YES;

    [[NSNotificationCenter defaultCenter] addObserver:self selector:@selector(handleDidPlayToEnd:) name:AVPlayerItemDidPlayToEndTimeNotification object:item];
    [[NSNotificationCenter defaultCenter] addObserver:self selector:@selector(handleFailedToPlayToEnd:) name:AVPlayerItemFailedToPlayToEndTimeNotification object:item];
    [[NSNotificationCenter defaultCenter] addObserver:self selector:@selector(handlePlaybackStalled:) name:AVPlayerItemPlaybackStalledNotification object:item];

    if (self.spectrumBands > 0) {
        int bands = self.spectrumBands;
        WoxDarwinMediaSession *retainedSelf = [self retain];
        if (@available(macOS 12.0, *)) {
            [asset loadTracksWithMediaType:AVMediaTypeAudio completionHandler:^(NSArray<AVAssetTrack *> * _Nullable tracks, NSError * _Nullable error) {
                (void)error;
                AVAssetTrack *track = tracks.count > 0 ? [tracks[0] retain] : nil;
                dispatch_async(retainedSelf.controlQueue, ^{
                    if (track) {
                        [retainedSelf attachTapLocked:item track:track bands:bands];
                        [track release];
                    }
                    [retainedSelf release];
                });
            }];
        } else {
            [asset loadValuesAsynchronouslyForKeys:@[@"tracks"] completionHandler:^{
                AVAssetTrack *track = nil;
                if ([asset statusOfValueForKey:@"tracks" error:nil] == AVKeyValueStatusLoaded) {
                    NSArray<AVAssetTrack *> *tracks = [asset tracksWithMediaType:AVMediaTypeAudio];
                    if (tracks.count > 0) {
                        track = [tracks[0] retain];
                    }
                }
                dispatch_async(retainedSelf.controlQueue, ^{
                    if (track) {
                        [retainedSelf attachTapLocked:item track:track bands:bands];
                        [track release];
                    }
                    [retainedSelf release];
                });
            }];
        }
    }

    if (!self.pausedByUser) {
        [player play];
        if (self.isHTTP) {
            [self armStallTimerLocked:(self.hasPlayed ? 10.0 : 15.0)];
        }
    }
}

- (BOOL)scheduleReconnectLocked {
    if (self.stopped || self.pausedByUser) return NO;
    [self recordPlayingElapsedLocked];
    if (self.stablePlaySeconds >= 10.0) {
        self.retryCount = 0;
        self.stablePlaySeconds = 0;
    }
    self.lastPlayingTime = 0;

    int maxRetries = self.isHTTP ? 5 : 2;
    if (self.retryCount >= maxRetries) {
        return NO;
    }
    self.retryCount++;
    static const int64_t kBackoffMs[] = {600, 1200, 2000, 3000, 5000};
    int idx = self.retryCount - 1;
    if (idx >= 5) idx = 4;
    int64_t delayMs = kBackoffMs[idx];

    [self teardownPlayerLocked];
    uint64_t gen = self.retryGeneration;
    woxEmitStateAsync(self.sessionID, WOX_AUDIO_STATE_CONNECTING, nil);

    WoxDarwinMediaSession *retainedSelf = [self retain];
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, delayMs * NSEC_PER_MSEC), self.controlQueue, ^{
        if (!retainedSelf.stopped && !retainedSelf.pausedByUser && retainedSelf.retryGeneration == gen) {
            [retainedSelf startPlayerLocked];
        }
        [retainedSelf release];
    });
    return YES;
}

- (void)handlePlaybackFailureLocked:(NSError *)err fallback:(NSString *)fallback {
    if (self.stopped) return;
    if (woxIsRecoverableDarwinError(err, self.isHTTP) && [self scheduleReconnectLocked]) {
        return;
    }

    NSString *msg = woxFormatDarwinError(err, fallback);
    [self teardownPlayerLocked];
    woxEmitStateAsync(self.sessionID, WOX_AUDIO_STATE_ERROR, msg);
}

- (void)observeValueForKeyPath:(NSString *)keyPath ofObject:(id)object change:(NSDictionary<NSKeyValueChangeKey,id> *)change context:(void *)context {
    (void)keyPath;
    (void)change;
    if (self.stopped) return;

    WoxDarwinMediaSession *retainedSelf = [self retain];
    if (context == kItemStatusCtx) {
        AVPlayerItem *observedItem = (AVPlayerItem *)object;
        dispatch_async(self.controlQueue, ^{
            if (!retainedSelf.stopped && retainedSelf.item == observedItem && observedItem.status == AVPlayerItemStatusFailed) {
                [retainedSelf handlePlaybackFailureLocked:observedItem.error fallback:@"playback failed"];
            }
            [retainedSelf release];
        });
        return;
    }
    if (context == kPlayerTimeControlCtx) {
        AVPlayer *observedPlayer = (AVPlayer *)object;
        dispatch_async(self.controlQueue, ^{
            if (!retainedSelf.stopped && retainedSelf.player == observedPlayer) {
                switch (observedPlayer.timeControlStatus) {
                    case AVPlayerTimeControlStatusPlaying:
                        if (retainedSelf.rebuffering) {
                            break;
                        }
                        if (!retainedSelf.hasPlayed && !retainedSelf.pausedByUser && [retainedSelf isLiveHTTPStreamLocked]) {
                            double ahead = [retainedSelf bufferedAheadSecondsLocked];
                            double initialTarget = wox_darwin_live_rebuffer_target_seconds(0);
                            if (ahead > 0.0 && ahead < initialTarget) {
                                [retainedSelf beginRebufferLocked:initialTarget];
                                break;
                            }
                        }
                        [retainedSelf cancelStallTimerLocked];
                        [retainedSelf cancelRebufferTimerLocked];
                        retainedSelf.hasPlayed = YES;
                        if (retainedSelf.playingSince == 0) {
                            retainedSelf.playingSince = CFAbsoluteTimeGetCurrent();
                        }
                        retainedSelf.lastPlayingTime = CFAbsoluteTimeGetCurrent();
                        woxEmitStateAsync(retainedSelf.sessionID, WOX_AUDIO_STATE_PLAYING, nil);
                        break;
                    case AVPlayerTimeControlStatusPaused:
                        [retainedSelf recordPlayingElapsedLocked];
                        [retainedSelf cancelStallTimerLocked];
                        // Ignore internal Paused transitions AVPlayer emits around rebuffering, item errors, or EOF.
                        if (retainedSelf.pausedByUser) {
                            woxEmitStateAsync(retainedSelf.sessionID, WOX_AUDIO_STATE_PAUSED, nil);
                        }
                        break;
                    case AVPlayerTimeControlStatusWaitingToPlayAtSpecifiedRate:
                        if (retainedSelf.rebuffering) {
                            break;
                        }
                        if (!retainedSelf.pausedByUser && retainedSelf.isHTTP && retainedSelf.hasPlayed && [retainedSelf isLiveHTTPStreamLocked]) {
                            // Only enter rebuffer hysteresis when the buffer actually ran low;
                            // ignore the brief Waiting transition right after resuming from a full buffer.
                            double ahead = [retainedSelf bufferedAheadSecondsLocked];
                            if (ahead < 1.5 || retainedSelf.item.isPlaybackBufferEmpty) {
                                [retainedSelf handleLiveStallLocked];
                                break;
                            }
                        }
                        [retainedSelf recordPlayingElapsedLocked];
                        if (!retainedSelf.pausedByUser && retainedSelf.isHTTP) {
                            [retainedSelf armStallTimerLocked:(retainedSelf.hasPlayed ? 10.0 : 15.0)];
                        }
                        woxEmitStateAsync(retainedSelf.sessionID, WOX_AUDIO_STATE_CONNECTING, nil);
                        break;
                }
            }
            [retainedSelf release];
        });
        return;
    }
    [retainedSelf release];
}

- (void)handlePlaybackStalled:(NSNotification *)note {
    AVPlayerItem *observedItem = (AVPlayerItem *)note.object;
    if (self.stopped) return;
    WoxDarwinMediaSession *retainedSelf = [self retain];
    dispatch_async(self.controlQueue, ^{
        if (!retainedSelf.stopped && retainedSelf.item == observedItem && !retainedSelf.pausedByUser && retainedSelf.isHTTP) {
            if ([retainedSelf isLiveHTTPStreamLocked]) {
                [retainedSelf handleLiveStallLocked];
            } else {
                [retainedSelf recordPlayingElapsedLocked];
                woxEmitStateAsync(retainedSelf.sessionID, WOX_AUDIO_STATE_CONNECTING, nil);
                [retainedSelf armStallTimerLocked:10.0];
            }
        }
        [retainedSelf release];
    });
}

- (void)handleDidPlayToEnd:(NSNotification *)note {
    AVPlayerItem *observedItem = (AVPlayerItem *)note.object;
    if (self.stopped) return;
    WoxDarwinMediaSession *retainedSelf = [self retain];
    dispatch_async(self.controlQueue, ^{
        if (!retainedSelf.stopped && retainedSelf.item == observedItem) {
            if (retainedSelf.loop) {
                [retainedSelf.player seekToTime:kCMTimeZero];
                [retainedSelf.player play];
            } else if (retainedSelf.hasPlayed && !retainedSelf.pausedByUser && [retainedSelf isLiveHTTPStreamLocked]) {
                // Live radio streams have indefinite duration; an unexpected EOF means the upstream closed the connection.
                if (![retainedSelf scheduleReconnectLocked]) {
                    [retainedSelf teardownPlayerLocked];
                    woxEmitStateAsync(retainedSelf.sessionID, WOX_AUDIO_STATE_ENDED, nil);
                }
            } else {
                woxEmitStateAsync(retainedSelf.sessionID, WOX_AUDIO_STATE_ENDED, nil);
            }
        }
        [retainedSelf release];
    });
}

- (void)handleFailedToPlayToEnd:(NSNotification *)note {
    AVPlayerItem *observedItem = (AVPlayerItem *)note.object;
    if (self.stopped) return;
    NSError *err = [note.userInfo[AVPlayerItemFailedToPlayToEndTimeErrorKey] retain];
    WoxDarwinMediaSession *retainedSelf = [self retain];
    dispatch_async(self.controlQueue, ^{
        if (!retainedSelf.stopped && retainedSelf.item == observedItem) {
            [retainedSelf handlePlaybackFailureLocked:err fallback:@"stream failed"];
        }
        [err release];
        [retainedSelf release];
    });
}

- (void)cleanupLocked {
    if (self.stopped) return;
    self.stopped = YES;
    [self teardownPlayerLocked];
}

@end

void *wox_darwin_media_start(uint64_t session_id, const char *source, float volume, int loop, float crossfade_seconds, int spectrum_bands, int paused, int video, char *err_buf, int err_len) {
    @autoreleasepool {
        if (!source || source[0] == '\0') {
            copyErr(err_buf, err_len, nil, "audio source is required");
            return NULL;
        }
        NSString *srcStr = [NSString stringWithUTF8String:source];
        BOOL isHTTP = ([srcStr hasPrefix:@"http://"] || [srcStr hasPrefix:@"https://"]);
        NSURL *url = isHTTP ? [NSURL URLWithString:srcStr] : [NSURL fileURLWithPath:srcStr];
        if (!url) {
            copyErr(err_buf, err_len, nil, "invalid audio source URL");
            return NULL;
        }

        WoxDarwinMediaSession *session = [[WoxDarwinMediaSession alloc] init];
        session.sessionID = session_id;
        session.sourceURL = url;
        session.isHTTP = isHTTP;
        session.volume = volume < 0.0f ? 0.0f : (volume > 1.0f ? 1.0f : volume);
        session.loop = loop ? YES : NO;
        session.crossfadeSeconds = crossfade_seconds > 0.0f ? crossfade_seconds : 0.0f;
        session.spectrumBands = spectrum_bands;
        session.pausedByUser = paused != 0;
        session.video = video != 0;
        session.controlQueue = dispatch_queue_create("com.wox.audio.control", DISPATCH_QUEUE_SERIAL);

        dispatch_sync(session.controlQueue, ^{
            [session startPlayerLocked];
        });
        return (void *)session;
    }
}

void wox_darwin_media_pause(void *handle) {
    if (!handle) return;
    @autoreleasepool {
        WoxDarwinMediaSession *session = [(WoxDarwinMediaSession *)handle retain];
        dispatch_async(session.controlQueue, ^{
            if (!session.stopped) {
                session.pausedByUser = YES;
                session.rebuffering = NO;
                session.retryGeneration++;
                [session recordPlayingElapsedLocked];
                [session cancelStallTimerLocked];
                [session cancelRebufferTimerLocked];
                if (session.item) {
                    session.item.canUseNetworkResourcesForLiveStreamingWhilePaused = NO;
                }
                if (session.useAudioPlayer) {
                    [session cancelLoopTimerLocked];
                    [session.audioPrimary pause];
                    if (session.crossfadeActive && session.audioSecondary) {
                        [session.audioSecondary pause];
                    }
                    woxEmitStateAsync(session.sessionID, WOX_AUDIO_STATE_PAUSED, nil);
                } else if (session.player) {
                    BOOL alreadyPaused = session.player.timeControlStatus == AVPlayerTimeControlStatusPaused;
                    [session.player pause];
                    if (alreadyPaused) {
                        woxEmitStateAsync(session.sessionID, WOX_AUDIO_STATE_PAUSED, nil);
                    }
                } else {
                    woxEmitStateAsync(session.sessionID, WOX_AUDIO_STATE_PAUSED, nil);
                }
            }
            [session release];
        });
    }
}

void wox_darwin_media_resume(void *handle) {
    if (!handle) return;
    @autoreleasepool {
        WoxDarwinMediaSession *session = [(WoxDarwinMediaSession *)handle retain];
        dispatch_async(session.controlQueue, ^{
            if (!session.stopped) {
                session.pausedByUser = NO;
                session.rebuffering = NO;
                session.retryGeneration++;
                [session cancelRebufferTimerLocked];
                if (session.item && session.isHTTP) {
                    session.item.canUseNetworkResourcesForLiveStreamingWhilePaused = YES;
                }
                if (session.useAudioPlayer && session.audioPrimary) {
                    [session.audioPrimary play];
                    if (session.crossfadeActive && session.audioSecondary) {
                        [session.audioSecondary play];
                        session.crossfadeLastTick = CFAbsoluteTimeGetCurrent();
                        [session scheduleCrossfadeTickLocked];
                    } else if (session.audioSecondary) {
                        double rem = session.audioPrimary.duration - session.audioPrimary.currentTime - session.effectiveFade;
                        [session scheduleLoopLeadInLocked:rem];
                    }
                    woxEmitStateAsync(session.sessionID, WOX_AUDIO_STATE_PLAYING, nil);
                } else if (session.player) {
                    [session.player play];
                    if (session.isHTTP) {
                        [session armStallTimerLocked:10.0];
                    }
                } else {
                    [session startPlayerLocked];
                }
            }
            [session release];
        });
    }
}

void wox_darwin_media_stop(void *handle) {
    if (!handle) return;
    @autoreleasepool {
        WoxDarwinMediaSession *session = (WoxDarwinMediaSession *)handle;
        dispatch_sync(session.controlQueue, ^{
            [session cleanupLocked];
        });
        [session release];
    }
}

void wox_darwin_media_set_volume(void *handle, float volume) {
    if (!handle) return;
    @autoreleasepool {
        WoxDarwinMediaSession *session = [(WoxDarwinMediaSession *)handle retain];
        float clamped = volume < 0.0f ? 0.0f : (volume > 1.0f ? 1.0f : volume);
        dispatch_async(session.controlQueue, ^{
            if (!session.stopped) {
                session.volume = clamped;
                if (session.useAudioPlayer) {
                    [session applyCrossfadeVolumesLocked];
                } else {
                    session.player.volume = clamped;
                }
            }
            [session release];
        });
    }
}

double wox_darwin_media_position(void *handle) {
    if (!handle) return 0;
    @autoreleasepool {
        WoxDarwinMediaSession *session = (WoxDarwinMediaSession *)handle;
        __block double out = 0;
        dispatch_sync(session.controlQueue, ^{
            if (!session.stopped) {
                if (session.useAudioPlayer && session.audioPrimary) {
                    double sec = session.audioPrimary.currentTime;
                    if (isfinite(sec) && sec > 0) {
                        out = sec;
                    }
                } else if (session.player) {
                    CMTime t = session.player.currentTime;
                    if (CMTIME_IS_NUMERIC(t)) {
                        double sec = CMTimeGetSeconds(t);
                        if (isfinite(sec) && sec > 0) {
                            out = sec;
                        }
                    }
                }
            }
        });
        return out;
    }
}

double wox_darwin_media_duration(void *handle) {
    if (!handle) return 0;
    @autoreleasepool {
        WoxDarwinMediaSession *session = (WoxDarwinMediaSession *)handle;
        __block double out = 0;
        dispatch_sync(session.controlQueue, ^{
            if (!session.stopped) {
                if (session.useAudioPlayer && session.audioPrimary) {
                    double sec = session.audioPrimary.duration;
                    if (isfinite(sec) && sec > 0) {
                        out = sec;
                    }
                } else if (session.item) {
                    CMTime d = session.item.duration;
                    if (CMTIME_IS_NUMERIC(d)) {
                        double sec = CMTimeGetSeconds(d);
                        if (isfinite(sec) && sec > 0) {
                            out = sec;
                        }
                    }
                }
            }
        });
        return out;
    }
}

int wox_darwin_classify_test_error(const char *domain, int code, const char *nested_domain, int nested_code, int is_http, char *out_buf, int out_len) {
    @autoreleasepool {
        NSError *nested = nil;
        if (nested_domain && nested_domain[0] != '\0') {
            nested = [NSError errorWithDomain:[NSString stringWithUTF8String:nested_domain]
                                         code:nested_code
                                     userInfo:@{NSLocalizedDescriptionKey: @"nested failure"}];
        }
        NSMutableDictionary *userInfo = [NSMutableDictionary dictionaryWithObject:@"top failure" forKey:NSLocalizedDescriptionKey];
        if (nested) {
            userInfo[NSUnderlyingErrorKey] = nested;
        }
        NSError *err = [NSError errorWithDomain:[NSString stringWithUTF8String:(domain ? domain : "CoreMediaErrorDomain")]
                                           code:code
                                       userInfo:userInfo];
        BOOL recoverable = woxIsRecoverableDarwinError(err, is_http != 0);
        NSString *formatted = woxFormatDarwinError(err, @"fallback");
        if (out_buf && out_len > 0) {
            snprintf(out_buf, (size_t)out_len, "%s", formatted.UTF8String ? formatted.UTF8String : "");
        }
        return recoverable ? 1 : 0;
    }
}

int wox_media_seek(void *handle, double seconds) {
    @autoreleasepool {
        WoxDarwinMediaSession *s = (WoxDarwinMediaSession *)handle;
        __block int ok = 0;
        dispatch_sync(s.controlQueue, ^{
            if (s.stopped) return;
            if (s.useAudioPlayer) {
                s.audioPrimary.currentTime = seconds;
                ok = 1;
            } else if (s.player) {
                [s.player seekToTime:CMTimeMakeWithSeconds(seconds, 600)
                    toleranceBefore:kCMTimeZero toleranceAfter:kCMTimeZero];
                ok = 1;
            }
        });
        return ok;
    }
}

// AVPlayer owns the clock for both audio and picture, including paused seeks.
uint8_t *wox_media_frame(void *handle, int *width, int *height) {
    @autoreleasepool {
        WoxDarwinMediaSession *s = (WoxDarwinMediaSession *)handle;
        __block CVPixelBufferRef buffer = NULL;
        dispatch_sync(s.controlQueue, ^{
            if (s.stopped || !s.videoOutput || !s.player) return;
            CMTime now = s.player.currentTime;
            if ([s.videoOutput hasNewPixelBufferForItemTime:now]) {
                buffer = [s.videoOutput copyPixelBufferForItemTime:now itemTimeForDisplay:NULL];
            }
        });
        if (!buffer) return NULL;
        uint8_t *out = NULL;
        if (CVPixelBufferLockBaseAddress(buffer, kCVPixelBufferLock_ReadOnly) == kCVReturnSuccess) {
            out = wox_copy_frame(CVPixelBufferGetBaseAddress(buffer), (int)CVPixelBufferGetWidth(buffer),
                (int)CVPixelBufferGetHeight(buffer), (int)CVPixelBufferGetBytesPerRow(buffer), 1, width, height);
            CVPixelBufferUnlockBaseAddress(buffer, kCVPixelBufferLock_ReadOnly);
        }
        CVPixelBufferRelease(buffer);
        return out;
    }
}
