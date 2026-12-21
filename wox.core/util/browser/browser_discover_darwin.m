//go:build darwin

#import "browser_discover_darwin.h"
#import <Cocoa/Cocoa.h>
#import <CoreServices/CoreServices.h>
#import <UniformTypeIdentifiers/UniformTypeIdentifiers.h>
#include <stdlib.h>
#include <string.h>

static BOOL wox_is_known_browser_bundle_id(NSString *bundleID) {
  if (bundleID.length == 0) {
    return NO;
  }
  NSString *lower = [bundleID lowercaseString];
  NSArray<NSString *> *prefixes = @[
    @"com.apple.safari",
    @"com.google.chrome",
    @"org.chromium.",
    @"com.microsoft.edgemac",
    @"org.mozilla.",
    @"com.brave.",
    @"com.operasoftware.",
    @"com.vivaldi.",
    @"company.thebrowser.",
    @"app.zen-browser.",
    @"com.kagi.kagimacos",
  ];
  for (NSString *prefix in prefixes) {
    if ([lower hasPrefix:prefix]) {
      return YES;
    }
  }
  return NO;
}

static NSString *wox_browser_https_handler_rank(NSBundle *bundle) {
  NSArray *urlTypes = [bundle objectForInfoDictionaryKey:@"CFBundleURLTypes"];
  if (![urlTypes isKindOfClass:[NSArray class]]) {
    return @"";
  }
  for (id item in urlTypes) {
    if (![item isKindOfClass:[NSDictionary class]]) {
      continue;
    }
    NSArray *schemes = item[@"CFBundleURLSchemes"];
    if (![schemes isKindOfClass:[NSArray class]]) {
      continue;
    }
    for (id scheme in schemes) {
      if ([scheme isKindOfClass:[NSString class]] && [[scheme lowercaseString] isEqualToString:@"https"]) {
        id rank = item[@"LSHandlerRank"];
        return [rank isKindOfClass:[NSString class]] ? rank : @"";
      }
    }
  }
  return @"";
}

static NSDictionary *wox_browser_app_dict(NSURL *appURL) {
  if (appURL == nil || appURL.path.length == 0) {
    return nil;
  }
  NSBundle *bundle = [NSBundle bundleWithURL:appURL];
  NSString *bundleID = bundle.bundleIdentifier ?: @"";
  NSString *name = [bundle objectForInfoDictionaryKey:@"CFBundleDisplayName"];
  if (![name isKindOfClass:[NSString class]] || name.length == 0) {
    name = [bundle objectForInfoDictionaryKey:@"CFBundleName"];
  }
  if (![name isKindOfClass:[NSString class]] || name.length == 0) {
    name = [[appURL URLByDeletingPathExtension] lastPathComponent] ?: @"";
  }
  return @{
    @"path" : appURL.path,
    @"bundleId" : bundleID,
    @"name" : name,
    @"httpsRank" : wox_browser_https_handler_rank(bundle),
  };
}

static char *wox_browser_json_strdup(id obj) {
  if (obj == nil) {
    return NULL;
  }
  NSError *err = nil;
  NSData *data = [NSJSONSerialization dataWithJSONObject:obj options:0 error:&err];
  if (data == nil || err != nil) {
    return NULL;
  }
  NSString *json = [[NSString alloc] initWithData:data encoding:NSUTF8StringEncoding];
  const char *utf8 = [json UTF8String];
  return utf8 != NULL ? strdup(utf8) : NULL;
}

char *wox_browser_discover_darwin_json(void) {
  @autoreleasepool {
    NSURL *httpsURL = [NSURL URLWithString:@"https://example.com"];
    NSArray<NSURL *> *httpsApps = nil;
    NSMutableSet<NSString *> *htmlPaths = [NSMutableSet set];

    if (@available(macOS 12.0, *)) {
      httpsApps = [[NSWorkspace sharedWorkspace] URLsForApplicationsToOpenURL:httpsURL];
      NSArray<NSURL *> *htmlApps = [[NSWorkspace sharedWorkspace] URLsForApplicationsToOpenContentType:UTTypeHTML];
      for (NSURL *url in htmlApps) {
        if (url.path.length > 0) {
          [htmlPaths addObject:url.path];
        }
      }
    } else {
#pragma clang diagnostic push
#pragma clang diagnostic ignored "-Wdeprecated-declarations"
      CFArrayRef cfApps = LSCopyApplicationURLsForURL((__bridge CFURLRef)httpsURL, kLSRolesViewer | kLSRolesAll);
      if (cfApps != NULL) {
        httpsApps = CFBridgingRelease(cfApps);
      }
#pragma clang diagnostic pop
    }

    NSMutableArray<NSDictionary *> *result = [NSMutableArray array];
    for (NSURL *appURL in httpsApps) {
      NSDictionary *dict = wox_browser_app_dict(appURL);
      if (dict == nil) {
        continue;
      }
      NSString *path = dict[@"path"];
      NSString *bundleID = dict[@"bundleId"];
      BOOL handlesHTML = (htmlPaths.count == 0) || [htmlPaths containsObject:path];
      if (!handlesHTML && !wox_is_known_browser_bundle_id(bundleID)) {
        continue;
      }
      [result addObject:dict];
    }
    return wox_browser_json_strdup(result);
  }
}

char *wox_browser_default_app_darwin_json(void) {
  @autoreleasepool {
    NSURL *httpsURL = [NSURL URLWithString:@"https://example.com"];
    NSURL *appURL = [[NSWorkspace sharedWorkspace] URLForApplicationToOpenURL:httpsURL];
    NSDictionary *dict = wox_browser_app_dict(appURL);
    return wox_browser_json_strdup(dict);
  }
}
