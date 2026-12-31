#import <AppKit/AppKit.h>
#include <stdbool.h>

@interface WoxPermissionPromptActions : NSObject
@end

@implementation WoxPermissionPromptActions
- (void)continueRequest:(id)sender {
    [NSApp stopModalWithCode:NSModalResponseOK];
}

- (void)cancelRequest:(id)sender {
    [NSApp stopModalWithCode:NSModalResponseCancel];
}
@end

static NSTextField *permissionPromptLabel(const char *text, NSFont *font, NSColor *color, CGFloat width) {
    NSTextField *label = [NSTextField wrappingLabelWithString:[NSString stringWithUTF8String:text]];
    label.font = font;
    label.textColor = color;
    label.alignment = NSTextAlignmentNatural;
    label.selectable = NO;
    label.preferredMaxLayoutWidth = width;
    return label;
}

// Keep the buttons visible even if a plugin supplies a long explanation.
static NSView *permissionPromptReasonView(NSTextField *label, CGFloat width) {
    const CGFloat maxHeight = 160;
    CGFloat textHeight = ceil(label.intrinsicContentSize.height);
    if (textHeight <= maxHeight) {
        return label;
    }

    NSScrollView *scroll = [[[NSScrollView alloc] initWithFrame:NSMakeRect(0, 0, width, maxHeight)] autorelease];
    scroll.drawsBackground = NO;
    scroll.hasVerticalScroller = YES;
    scroll.autohidesScrollers = YES;
    scroll.scrollerStyle = NSScrollerStyleOverlay;
    // Leave room for the overlay scroller without indenting the explanation.
    const CGFloat scrollerInset = 18;
    label.preferredMaxLayoutWidth = width - scrollerInset;
    textHeight = ceil(label.intrinsicContentSize.height);
    NSView *document = [[[NSView alloc] initWithFrame:NSMakeRect(0, 0, width, textHeight)] autorelease];
    [document addSubview:label];
    label.translatesAutoresizingMaskIntoConstraints = NO;
    [NSLayoutConstraint activateConstraints:@[
        [label.leadingAnchor constraintEqualToAnchor:document.leadingAnchor],
        [label.trailingAnchor constraintEqualToAnchor:document.trailingAnchor constant:-scrollerInset],
        [label.topAnchor constraintEqualToAnchor:document.topAnchor],
        [label.bottomAnchor constraintEqualToAnchor:document.bottomAnchor],
    ]];
    scroll.documentView = document;
    [document scrollPoint:NSMakePoint(0, textHeight - maxHeight)];
    [scroll.heightAnchor constraintEqualToConstant:maxHeight].active = YES;
    return scroll;
}

// Let the title use the entire row when the plugin has no artwork.
static NSView *permissionPromptHeading(const char *title, NSImage *image, CGFloat width) {
    const CGFloat size = 28;
    const CGFloat spacing = 9;
    NSTextField *label = permissionPromptLabel(title, [NSFont systemFontOfSize:18 weight:NSFontWeightSemibold],
                                               NSColor.labelColor, image ? width - size - spacing : width);
    label.maximumNumberOfLines = 3;
    if (!image) {
        return label;
    }
    NSImageView *icon = [NSImageView imageViewWithImage:image];
    icon.imageScaling = NSImageScaleProportionallyUpOrDown;
    [icon setAccessibilityElement:NO];
    [icon.widthAnchor constraintEqualToConstant:size].active = YES;
    [icon.heightAnchor constraintEqualToConstant:size].active = YES;

    NSStackView *row = [NSStackView stackViewWithViews:@[icon, label]];
    row.orientation = NSUserInterfaceLayoutOrientationHorizontal;
    row.alignment = NSLayoutAttributeCenterY;
    row.spacing = spacing;
    return row;
}

// Build the permission explanation separately from running the modal session.
static NSPanel *permissionPromptPanel(const char *title, const char *reason, const char *nextStep,
                                      const char *continueLabel, const char *cancelLabel, NSImage *pluginIcon) {
    const CGFloat width = 448;
    const CGFloat padding = 24;
    const CGFloat innerWidth = width - 2 * padding;
    NSPanel *panel = [[NSPanel alloc] initWithContentRect:NSMakeRect(0, 0, width, 240)
                                              styleMask:NSWindowStyleMaskTitled | NSWindowStyleMaskFullSizeContentView
                                                backing:NSBackingStoreBuffered
                                                  defer:NO
                                                 screen:NSScreen.mainScreen];
    panel.title = [NSString stringWithUTF8String:title];
    panel.titleVisibility = NSWindowTitleHidden;
    panel.titlebarAppearsTransparent = YES;
    panel.releasedWhenClosed = NO;

    NSView *request = permissionPromptHeading(title, pluginIcon, innerWidth);
    NSTextField *explanation = permissionPromptLabel(reason, [NSFont systemFontOfSize:13],
                                                     NSColor.labelColor, innerWidth);
    NSView *reasonView = permissionPromptReasonView(explanation, innerWidth);
    NSTextField *hint = permissionPromptLabel(nextStep, [NSFont systemFontOfSize:12],
                                              NSColor.secondaryLabelColor, innerWidth);

    WoxPermissionPromptActions *actions = [[[WoxPermissionPromptActions alloc] init] autorelease];
    NSButton *cancel = [NSButton buttonWithTitle:[NSString stringWithUTF8String:cancelLabel]
                                         target:actions action:@selector(cancelRequest:)];
    NSButton *proceed = [NSButton buttonWithTitle:[NSString stringWithUTF8String:continueLabel]
                                          target:actions action:@selector(continueRequest:)];
    cancel.controlSize = NSControlSizeLarge;
    proceed.controlSize = NSControlSizeLarge;
    cancel.keyEquivalent = @"\033";
    proceed.keyEquivalent = @"\r";
    panel.defaultButtonCell = proceed.cell;
    panel.initialFirstResponder = proceed;

    NSStackView *buttons = [NSStackView stackViewWithViews:@[cancel, proceed]];
    buttons.distribution = NSStackViewDistributionFillEqually;
    buttons.spacing = 10;

    NSStackView *stack = [NSStackView stackViewWithViews:@[request, reasonView, hint, buttons]];
    stack.orientation = NSUserInterfaceLayoutOrientationVertical;
    stack.alignment = NSLayoutAttributeLeading;
    stack.distribution = NSStackViewDistributionFill;
    stack.spacing = 8;
    [stack setCustomSpacing:20 afterView:hint];
    stack.translatesAutoresizingMaskIntoConstraints = NO;
    [NSLayoutConstraint activateConstraints:@[
        [stack.widthAnchor constraintEqualToConstant:innerWidth],
        [request.widthAnchor constraintEqualToAnchor:stack.widthAnchor],
        [reasonView.widthAnchor constraintEqualToAnchor:stack.widthAnchor],
        [hint.widthAnchor constraintEqualToAnchor:stack.widthAnchor],
        [buttons.widthAnchor constraintEqualToAnchor:stack.widthAnchor],
    ]];

    [panel setContentSize:NSMakeSize(width, ceil(stack.fittingSize.height) + 2 * padding)];
    NSView *content = panel.contentView;
    [content addSubview:stack];
    [NSLayoutConstraint activateConstraints:@[
        [stack.centerXAnchor constraintEqualToAnchor:content.centerXAnchor],
        [stack.topAnchor constraintEqualToAnchor:content.topAnchor constant:padding],
        [stack.bottomAnchor constraintEqualToAnchor:content.bottomAnchor constant:-padding],
    ]];

    return [panel autorelease];
}

static NSImage *permissionPromptImage(const void *bytes, size_t length) {
    if (!bytes || !length) {
        return nil;
    }
    NSData *data = [NSData dataWithBytes:bytes length:length];
    return [[[NSImage alloc] initWithData:data] autorelease];
}

bool woxConfirmOSPermissionReason(const char *title, const char *reason, const char *nextStep,
                                  const char *continueLabel, const char *cancelLabel,
                                  const void *pluginIconPNG, size_t pluginIconSize) {
    @autoreleasepool {
        NSImage *pluginIcon = permissionPromptImage(pluginIconPNG, pluginIconSize);
        NSPanel *panel = permissionPromptPanel(title, reason, nextStep, continueLabel, cancelLabel, pluginIcon);
        [panel center];
        [NSApp activateIgnoringOtherApps:YES];
        NSInteger response = [NSApp runModalForWindow:panel];
        [panel close];
        return response == NSModalResponseOK;
    }
}
