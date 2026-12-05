#import "../audio_darwin.m"

void woxDarwinAudioOnState(uint64_t sessionID, int stateCode, char *errMsg) {}
void woxDarwinAudioOnPCM(uint64_t sessionID, float *samples, int count, int sampleRate) {}

int main(void) {
    @autoreleasepool {
        __weak AVPlayer *player;
        __weak AVPlayerItem *item;
        WoxDarwinMediaSession *session = [[WoxDarwinMediaSession alloc] init];
        @autoreleasepool {
            session.item = [AVPlayerItem playerItemWithAsset:[AVMutableComposition composition]];
            session.player = [AVPlayer playerWithPlayerItem:session.item];
            player = session.player;
            item = session.item;
        }
        @autoreleasepool {
            wox_darwin_media_pause(session);
            if (!player || !item) return 1;
            wox_darwin_media_stop(session);
        }

        // AVFoundation can release its own references asynchronously.
        NSDate *deadline = [NSDate dateWithTimeIntervalSinceNow:3];
        do {
            @autoreleasepool {
                if (!player && !item) return 0;
                [[NSRunLoop currentRunLoop] runUntilDate:[NSDate dateWithTimeIntervalSinceNow:0.01]];
            }
        } while ([deadline timeIntervalSinceNow] > 0);
        fprintf(stderr, "objects still alive after stop: AVPlayer=%d AVPlayerItem=%d\n", player != nil, item != nil);
        return 1;
    }
}
