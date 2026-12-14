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
//
// It also folds the phone, or opens it, when axx asks (FoldTo, hinge.go): Device Hub does it by
// sending the simulator a hinge sensor's angle, which SpringBoard takes from CoreMotion and acts
// on, and nothing outside the simulator can send one. SpringBoard has a tool of its own for its
// tests that moves the hinge from one angle to another (SBDisplayToolService's coordinator, the
// one SpringBoard's display test tool drives), and it acts on that angle as on the sensor's: it
// shows the screen that goes with it, and tells the apps' hinge interactions. axx writes the
// request in a file, "<udid>.fold" (an id, and "closed", "half" or "open"), and notifies
// SpringBoard; SpringBoard moves the hinge, and answers in "<udid>.fold-done": the id, and "ok"
// or why it could not.

#import <Foundation/Foundation.h>
#import <notify.h>
#import <objc/message.h>
#import <objc/runtime.h>
#import <stdlib.h>
#import <string.h>
#import <unistd.h>

// statusFile is a file of the folder axx gives (AXX_SPRINGBOARD_STATUS), named for the simulator
// and suffix: nil when axx did not start the simulator's processes with its folder.
static NSString *statusFile(NSString *suffix) {
  const char *dir = getenv("AXX_SPRINGBOARD_STATUS");
  const char *udid = getenv("SIMULATOR_UDID");
  if (dir == NULL || udid == NULL) {
    return nil;
  }
  return [NSString stringWithFormat:@"%s/%s.%@", dir, udid, suffix];
}

// hingeFile is where SpringBoard says how the phone is folded.
static NSString *hingeFile(void) { return statusFile(@"hinge"); }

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

// status is what the hinge said last (UIHingeStatus), settling whether SpringBoard is looked at
// again for it soon (settle), said and saidOn what was said last, and heard whether a window of
// SpringBoard's heard the hinge: all touched on the main queue alone.
static NSInteger status;
static BOOL settling;
static NSString *said;
static long long saidOn;
static BOOL heard;

static id send(id target, const char *selector) {
  SEL sel = sel_registerName(selector);
  return [target respondsToSelector:sel] ? ((id (*)(id, SEL))objc_msgSend)(target, sel) : nil;
}

// screensCoordinator is SpringBoard's coordinator of which of its screens is on (an
// SBDisplayContentModeCoordinator, which its display test tool holds); nil on an iOS whose
// SpringBoard has none as axx knows it.
static id screensCoordinator(void) {
  id tool = send(send(objc_getClass("UIApplication"), "sharedApplication"), "displayToolService");
  Ivar ivar = tool == nil ? NULL : class_getInstanceVariable(object_getClass(tool), "_displayContentModeCoordinator");
  return ivar == NULL ? nil : object_getIvar(tool, ivar);
}

// displayOf is the number of a screen, as the simulator and WebDriverAgent number them (1, the
// main one: a folding iPhone's outer screen; 3, its inner one); 0 where it says none.
static long long displayOf(id screen) {
  id identity = send(screen, "displayIdentity");
  return [identity respondsToSelector:sel_registerName("displayID")] ? [[identity valueForKey:@"displayID"] longLongValue] : 0;
}

// settle says how the phone is folded, with the number of the screen SpringBoard has on, once
// SpringBoard is not switching its screens and the two agree: shut with its main screen on, partly
// or wholly open with the other. From shut to open, the hinge is partly open before SpringBoard
// switched, and iOS lights the inner screen a moment after the hinge said it is open (0.2 seconds
// on iOS 27.2), and shows the app on it as SpringBoard is done (0.5 seconds after): what films
// the phone switches screens when SpringBoard is done, never before. SpringBoard is looked at
// again each 50 ms meanwhile, for two seconds at most; a phone left between (partly open, its
// outer screen on) is said to be as its screen shows.
static void settle(int tries) {
  settling = NO;
  NSString *word = fold(status), *path = hingeFile();
  if (word == nil || path == nil) {
    return;
  }
  long long display = 0;
  id screens = screensCoordinator();
  if (screens != nil) {
    BOOL switching = send(screens, "currentTransitionContext") != nil;
    display = displayOf(send(send(screens, "activeWindowScene"), "screen"));
    long long main = displayOf(send(objc_getClass("UIScreen"), "mainScreen"));
    BOOL agree = display != 0 && (display == main) == (status == 1);
    if ((switching || !agree) && tries > 0) {
      settling = YES;
      dispatch_after(dispatch_time(DISPATCH_TIME_NOW, 50 * NSEC_PER_MSEC), dispatch_get_main_queue(), ^{
        settle(tries - 1);
      });
      return;
    }
    if (!agree && display != 0) {
      word = display == main ? @"closed" : (status == 1 ? @"half" : word);
    }
  }
  if ([word isEqualToString:said] && display == saidOn) {
    return;
  }
  said = word;
  saidOn = display;
  [[NSString stringWithFormat:@"%d %@ %lld\n", getpid(), word, display] writeToFile:path atomically:YES encoding:NSUTF8StringEncoding error:nil];
}

static void hear(NSInteger now) {
  status = now;
  if (!settling) {
    settle(40);
  }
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
        hear([[hinge valueForKey:@"status"] integerValue]);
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

// The request axx sends to fold the phone, or open it (hinge.go's foldNotification).
static const char *foldNotification = "com.nimbusxr.axx.fold";

// angleOf is the hinge's angle, in degrees, for each way the phone is left, as axx moves an
// Android emulator's hinge for it too: shut, partly open (as it stands on a table), open flat.
static float angleOf(NSString *word) {
  if ([word isEqualToString:@"half"]) {
    return 90;
  }
  if ([word isEqualToString:@"open"]) {
    return 180;
  }
  return 0;
}

static void answer(NSString *nonce, NSString *how) {
  [[NSString stringWithFormat:@"%@ %@\n", nonce, how] writeToFile:statusFile(@"fold-done") atomically:YES encoding:NSUTF8StringEncoding error:nil];
}

// moveHinge moves the hinge as axx asks, from the angle that goes with how the phone is folded
// now, over 0.6 seconds, as a hand opens it.
static void moveHinge(void) {
  NSString *request = [NSString stringWithContentsOfFile:statusFile(@"fold") encoding:NSUTF8StringEncoding error:nil];
  NSArray<NSString *> *words = [[request stringByTrimmingCharactersInSet:NSCharacterSet.whitespaceAndNewlineCharacterSet] componentsSeparatedByString:@" "];
  if (words.count != 2) {
    return;
  }
  NSString *nonce = words[0], *target = words[1];
  id app = ((id (*)(id, SEL))objc_msgSend)(objc_getClass("UIApplication"), sel_registerName("sharedApplication"));
  SEL service = sel_registerName("displayToolService");
  if (app == nil || ![app respondsToSelector:service]) {
    answer(nonce, @"this iOS's SpringBoard has no -[SpringBoard displayToolService] to move the hinge with");
    return;
  }
  id tool = ((id (*)(id, SEL))objc_msgSend)(app, service);
  Ivar swap = tool == nil ? NULL : class_getInstanceVariable(object_getClass(tool), "_swapCoordinator");
  id coordinator = swap == NULL ? nil : object_getIvar(tool, swap);
  // From an angle, to an angle (floats), over a duration, with a timing function and a block
  // called when the hinge is there: called otherwise, the call would pass its values wrongly.
  SEL run = sel_registerName("_runAngleTimerFromAngle:toAngle:duration:timingFunction:completion:");
  Method method = coordinator == nil ? NULL : class_getInstanceMethod(object_getClass(coordinator), run);
  if (method == NULL || strcmp(method_getTypeEncoding(method), "v48@0:8f16f20d24@32@?40") != 0) {
    answer(nonce, @"this iOS's SpringBoard has no -[SBDisplayToolServiceCoordinator _runAngleTimerFromAngle:toAngle:duration:timingFunction:completion:] as axx knows it, to move the hinge with");
    return;
  }
  id timing = ((id (*)(id, SEL, id))objc_msgSend)(objc_getClass("CAMediaTimingFunction"), sel_registerName("functionWithName:"), @"easeInEaseOut");
  ((void (*)(id, SEL, float, float, double, id, id))objc_msgSend)(coordinator, run, angleOf(said), angleOf(target), 0.6, timing, ^{
    answer(nonce, @"ok");
  });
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
  int token;
  notify_register_dispatch(foldNotification, &token, dispatch_get_main_queue(), ^(int t) {
    (void)t;
    moveHinge();
  });
}
