// SPDX-License-Identifier: Apache-2.0

// axx loads this library into the iOS simulators it boots (springboard.go). In SpringBoard, this
// part says how a folding iPhone is folded: shut, partly open or open, as iOS tells an app that
// asks with a hinge interaction (UIHingeInteraction, iOS 27.1).
//
// The Simulator folds its folding iPhone from Device Hub alone, and nothing outside the simulator
// says how it is: both its screens are on as XCTest lists them, and the outer one is the main
// screen whatever shows, so WebDriverAgent films and measures that one, black while the phone is
// open. axx reads what is said here (Fold, hinge.go), and has WebDriverAgent film the screen that
// shows.
//
// It writes a file in the folder axx gives (AXX_SPRINGBOARD_STATUS), named for the simulator:
// SpringBoard's process id, and "closed", "half" or "open", each time that changes. A window of
// SpringBoard's hears the hinge, shown or hidden: one window of each of its scenes listens. A
// folding iPhone's SpringBoard has a scene for each of its screens, whichever is on (iOS 27.2),
// and keeps their windows as long as it runs. On a phone that does not fold, every window hears
// that there is no hinge, and nothing is written.

#import <Foundation/Foundation.h>
#import <objc/message.h>
#import <objc/runtime.h>
#import <stdlib.h>
#import <string.h>
#import <unistd.h>

// hingeFile is where SpringBoard says how the phone is folded: nil when axx did not start the
// simulator's processes with its folder.
static NSString *hingeFile(void) {
  const char *dir = getenv("AXX_SPRINGBOARD_STATUS");
  const char *udid = getenv("SIMULATOR_UDID");
  if (dir == NULL || udid == NULL) {
    return nil;
  }
  return [NSString stringWithFormat:@"%s/%s.hinge", dir, udid];
}

// fold is the word axx draws a folding phone by, for UIHingeStatus's closed (1), partially open
// (2) and fully open (3); nil for unknown (0).
static NSString *fold(NSInteger status) {
  switch (status) {
  case 1:
    return @"closed";
  case 2:
    return @"half";
  case 3:
    return @"open";
  }
  return nil;
}

// said is what SpringBoard said last, and heard whether a window of its heard the hinge: both
// touched on the main queue alone.
static NSString *said;
static BOOL heard;

static void say(NSInteger status) {
  NSString *word = fold(status);
  NSString *path = hingeFile();
  if (word == nil || path == nil || [word isEqualToString:said]) {
    return;
  }
  said = word;
  [[NSString stringWithFormat:@"%d %@\n", getpid(), word] writeToFile:path atomically:YES encoding:NSUTF8StringEncoding error:nil];
}

static const char listening = 0;

// listen gives a window of each of SpringBoard's scenes a hinge interaction, where none of the
// scene's windows has one, and looks again each second until one hears the hinge, for two
// minutes: SpringBoard makes its scenes and windows as it starts, after this library's
// constructor, and a busy Mac starts it slowly.
static void listen(Class interaction, int tries) {
  id app = ((id (*)(id, SEL))objc_msgSend)(objc_getClass("UIApplication"), sel_registerName("sharedApplication"));
  NSSet *scenes = app == nil ? nil : ((id (*)(id, SEL))objc_msgSend)(app, sel_registerName("connectedScenes"));
  for (id scene in scenes) {
    if (![scene respondsToSelector:sel_registerName("windows")]) {
      continue; // a scene of no windows
    }
    NSArray *windows = ((id (*)(id, SEL))objc_msgSend)(scene, sel_registerName("windows"));
    BOOL has = NO;
    for (id window in windows) {
      has = has || objc_getAssociatedObject(window, &listening) != nil;
    }
    id window = windows.firstObject;
    if (has || window == nil) {
      continue;
    }
    id allocated = ((id (*)(id, SEL))objc_msgSend)(interaction, sel_registerName("alloc"));
    id listener = ((id (*)(id, SEL, id))objc_msgSend)(allocated, sel_registerName("initWithUpdateHandler:"), ^(id me, id update) {
      (void)me;
      id hinge = [update valueForKey:@"hinge"];
      if (hinge != nil) {
        heard = YES;
        say([[hinge valueForKey:@"status"] integerValue]);
      }
    });
    ((void (*)(id, SEL, id))objc_msgSend)(window, sel_registerName("addInteraction:"), listener);
    objc_setAssociatedObject(window, &listening, @YES, OBJC_ASSOCIATION_RETAIN_NONATOMIC);
  }
  if (tries > 1) {
    dispatch_after(dispatch_time(DISPATCH_TIME_NOW, NSEC_PER_SEC), dispatch_get_main_queue(), ^{
      if (!heard) {
        listen(interaction, tries - 1);
      }
    });
  }
}

__attribute__((constructor)) static void hinge(void) {
  // Decided with C alone, as background.m says why: the library is in every process.
  if (strcmp(getprogname(), "SpringBoard") != 0 || getenv("AXX_SPRINGBOARD_STATUS") == NULL) {
    return;
  }
  // An iOS before 27.1 has no hinge to hear, and no folding iPhone.
  Class interaction = objc_getClass("UIHingeInteraction");
  if (interaction == Nil) {
    return;
  }
  dispatch_async(dispatch_get_main_queue(), ^{
    listen(interaction, 120);
  });
}
