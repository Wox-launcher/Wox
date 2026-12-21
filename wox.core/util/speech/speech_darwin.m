#import <AVFoundation/AVFoundation.h>
#import <Foundation/Foundation.h>
#include <stdlib.h>
#include <string.h>
#include "speech_darwin.h"

extern void goSpeechEventCallback(unsigned long long seq, int eventType, const char *errMsg);

static char *dup_nsstring(NSString *s) {
    if (!s) {
        return strdup("");
    }
    const char *utf8 = [s UTF8String];
    return strdup(utf8 ? utf8 : "");
}

@interface WoxSpeechDelegate : NSObject <AVSpeechSynthesizerDelegate>
@property (nonatomic, strong) AVSpeechSynthesizer *synthesizer;
@property (nonatomic, assign) uint64_t currentSeq;
@property (nonatomic, strong) AVSpeechUtterance *currentUtterance;
@end

@implementation WoxSpeechDelegate

- (instancetype)init {
    self = [super init];
    if (self) {
        _synthesizer = [[AVSpeechSynthesizer alloc] init];
        _synthesizer.delegate = self;
        _currentSeq = 0;
    }
    return self;
}

- (void)speechSynthesizer:(AVSpeechSynthesizer *)synthesizer didStartSpeechUtterance:(AVSpeechUtterance *)utterance {
    if (utterance == self.currentUtterance && self.currentSeq != 0) {
        goSpeechEventCallback((unsigned long long)self.currentSeq, 1, "");
    }
}

- (void)speechSynthesizer:(AVSpeechSynthesizer *)synthesizer didFinishSpeechUtterance:(AVSpeechUtterance *)utterance {
    if (utterance == self.currentUtterance && self.currentSeq != 0) {
        uint64_t seq = self.currentSeq;
        self.currentSeq = 0;
        self.currentUtterance = nil;
        goSpeechEventCallback((unsigned long long)seq, 2, "");
    }
}

- (void)speechSynthesizer:(AVSpeechSynthesizer *)synthesizer didCancelSpeechUtterance:(AVSpeechUtterance *)utterance {
    if (utterance == self.currentUtterance && self.currentSeq != 0) {
        uint64_t seq = self.currentSeq;
        self.currentSeq = 0;
        self.currentUtterance = nil;
        goSpeechEventCallback((unsigned long long)seq, 3, "");
    }
}

@end

static WoxSpeechDelegate *shared_delegate(void) {
    static WoxSpeechDelegate *delegate = nil;
    static dispatch_once_t onceToken;
    dispatch_once(&onceToken, ^{
        delegate = [[WoxSpeechDelegate alloc] init];
    });
    return delegate;
}

int wox_speech_list_voices(wox_speech_voice_t **out_voices, int *out_count) {
    @autoreleasepool {
        NSArray<AVSpeechSynthesisVoice *> *voices = [AVSpeechSynthesisVoice speechVoices];
        NSString *defaultLang = [AVSpeechSynthesisVoice currentLanguageCode];
        int count = (int)[voices count];
        if (count == 0) {
            *out_voices = NULL;
            *out_count = 0;
            return 0;
        }
        wox_speech_voice_t *list = (wox_speech_voice_t *)calloc((size_t)count, sizeof(wox_speech_voice_t));
        if (!list) {
            return -1;
        }
        BOOL markedDefault = NO;
        for (int i = 0; i < count; i++) {
            AVSpeechSynthesisVoice *v = voices[(NSUInteger)i];
            list[i].id = dup_nsstring(v.identifier);
            list[i].name = dup_nsstring(v.name);
            list[i].language = dup_nsstring(v.language);
            NSString *gender = @"";
            if (@available(macOS 10.15, *)) {
                if (v.gender == AVSpeechSynthesisVoiceGenderMale) {
                    gender = @"male";
                } else if (v.gender == AVSpeechSynthesisVoiceGenderFemale) {
                    gender = @"female";
                }
            }
            list[i].gender = dup_nsstring(gender);
            if (!markedDefault && defaultLang && [v.language isEqualToString:defaultLang]) {
                list[i].is_default = 1;
                markedDefault = YES;
            }
        }
        *out_voices = list;
        *out_count = count;
        return 0;
    }
}

void wox_speech_free_voices(wox_speech_voice_t *voices, int count) {
    if (!voices) {
        return;
    }
    for (int i = 0; i < count; i++) {
        free(voices[i].id);
        free(voices[i].name);
        free(voices[i].language);
        free(voices[i].gender);
    }
    free(voices);
}

int wox_speech_speak(uint64_t seq, const char *text, const char *language, const char *voice_id, double rate, double pitch, double volume) {
    if (!text || text[0] == '\0') {
        return -1;
    }
    @autoreleasepool {
        NSString *nsText = [NSString stringWithUTF8String:text];
        if (!nsText) {
            return -2;
        }
        NSString *nsLang = (language && language[0] != '\0') ? [NSString stringWithUTF8String:language] : nil;
        NSString *nsVoiceId = (voice_id && voice_id[0] != '\0') ? [NSString stringWithUTF8String:voice_id] : nil;

        AVSpeechUtterance *utterance = [AVSpeechUtterance speechUtteranceWithString:nsText];
        if (nsVoiceId) {
            AVSpeechSynthesisVoice *v = [AVSpeechSynthesisVoice voiceWithIdentifier:nsVoiceId];
            if (v) {
                utterance.voice = v;
            }
        }
        if (!utterance.voice && nsLang) {
            AVSpeechSynthesisVoice *v = [AVSpeechSynthesisVoice voiceWithLanguage:nsLang];
            if (v) {
                utterance.voice = v;
            }
        }

        float mappedRate = AVSpeechUtteranceDefaultSpeechRate * (float)rate;
        if (mappedRate < AVSpeechUtteranceMinimumSpeechRate) {
            mappedRate = AVSpeechUtteranceMinimumSpeechRate;
        }
        if (mappedRate > AVSpeechUtteranceMaximumSpeechRate) {
            mappedRate = AVSpeechUtteranceMaximumSpeechRate;
        }
        utterance.rate = mappedRate;
        utterance.pitchMultiplier = (float)pitch;
        utterance.volume = (float)volume;

        WoxSpeechDelegate *d = shared_delegate();
        dispatch_async(dispatch_get_main_queue(), ^{
            if (d.synthesizer.isSpeaking) {
                [d.synthesizer stopSpeakingAtBoundary:AVSpeechBoundaryImmediate];
            }
            d.currentSeq = seq;
            d.currentUtterance = utterance;
            [d.synthesizer speakUtterance:utterance];
        });
        return 0;
    }
}

int wox_speech_stop(uint64_t seq) {
    @autoreleasepool {
        WoxSpeechDelegate *d = shared_delegate();
        dispatch_async(dispatch_get_main_queue(), ^{
            if (seq == 0 || d.currentSeq == seq) {
                [d.synthesizer stopSpeakingAtBoundary:AVSpeechBoundaryImmediate];
            }
        });
        return 0;
    }
}
