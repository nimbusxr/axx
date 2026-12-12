// SPDX-License-Identifier: Apache-2.0

// axx loads this library into the iOS simulators it boots (springboard.go). In an app, this part
// corrects one answer of UIKit's accessibility: the one Apple's test framework, and so
// WebDriverAgent, has an element's "visible" from.
//
// An element is visible when it is what is at its place on the screen: UIKit hit-tests a point of
// it, and looks at what the test finds. A view may have the test look into it at a point outside
// its bounds (_accessibilityAllowOutOfBoundsHitTestAtPoint:withEvent:), for what it holds there;
// SwiftUI's wrapper of a UIKit view, which has no size, does at every point. A hit test made for
// automation (its event says so; VoiceOver's does not) then answers with such a view itself when
// nothing it holds is at the point: a view of no size, as what is at a point that is not in it.
// Where a bar floats over a page, its buttons are in such wrappers, in a view as large as the
// screen, in front of the page: the wrapper is what is at every point of the screen, and nothing
// of the page behind it is visible. So it is on an iPhone that folds, shut, whose back button
// floats: a page with one has no visible text, row, button or navigation bar, and a step finds
// nothing there (iOS 27.2).
//
// Here a hit test made for automation answers as the others do: a view is not what is at a point
// outside it, and the test goes on to what is behind. Only that answer changes: the view that
// was asked, for a point UIKit's accessibility says is not inside it. Where UIKit answers
// rightly (every other iPhone's pages, as far as axx's tests read them) nothing does.
//
// UIKit's accessibility is not in an app when it starts: iOS loads it later, as bundles (in a
// simulator WebDriverAgent runs on, while the app starts, well before anything asks). This part
// looks for it at each image the app loads, until it is there.

#import <CoreGraphics/CGGeometry.h>
#import <Foundation/Foundation.h>
#import <mach-o/dyld.h>
#import <objc/message.h>
#import <objc/runtime.h>
#import <stdatomic.h>
#import <stdlib.h>
#import <string.h>

static atomic_flag correcting = ATOMIC_FLAG_INIT;
static atomic_bool corrected, watching;

// correct puts the correction in, once, when UIKit's accessibility is in the app: its hit test
// of a view, and what says whether a point is inside one (which knows the views that are hit by
// their accessibility frame).
static void correct(void) {
  if (atomic_load(&corrected)) {
    return;
  }
  Class view = objc_getClass("UIView");
  SEL hitTest = sel_registerName("__accessibilityHitTest:withEvent:");
  SEL inside = sel_registerName("_accessibilityPointInside:withEvent:");
  SEL automation = sel_registerName("_accessibilityAutomationHitTest");
  Method method = view == Nil ? NULL : class_getInstanceMethod(view, hitTest);
  if (method == NULL || class_getInstanceMethod(view, inside) == NULL || atomic_flag_test_and_set(&correcting)) {
    return;
  }
  id (*original)(id, SEL, CGPoint, id) = (id (*)(id, SEL, CGPoint, id))method_getImplementation(method);
  method_setImplementation(method, imp_implementationWithBlock(^id(id self, CGPoint point, id event) {
                             id hit = original(self, hitTest, point, event);
                             if (hit != self || event == nil || ![event respondsToSelector:automation] || !((BOOL (*)(id, SEL))objc_msgSend)(event, automation) || ![self respondsToSelector:inside]) {
                               return hit;
                             }
                             return ((BOOL (*)(id, SEL, CGPoint, id))objc_msgSend)(self, inside, point, event) ? hit : nil;
                           }));
  atomic_store(&corrected, YES);
}

// loaded is dyld's call for each image the app loads. What an image brings may be in only once
// the image is set up, after this call: it looks now, for what the images before it brought, and
// again when the main queue is free.
static void loaded(const struct mach_header *header, intptr_t slide) {
  if (!atomic_load(&watching) || atomic_load(&corrected)) {
    return;
  }
  correct();
  if (!atomic_load(&corrected)) {
    dispatch_async(dispatch_get_main_queue(), ^{
      correct();
    });
  }
}

__attribute__((constructor)) static void visibleElements(void) {
  // Decided with C alone, as background.m says why: the library is in every process. An app here
  // is any, iOS's own too: a scenario reads Settings, and the document picker.
  const char *job = getenv("XPC_SERVICE_NAME");
  if (job == NULL || strncmp(job, "UIKitApplication:", 17) != 0) {
    return;
  }
  correct();
  // dyld calls loaded for every image the app has already, at once: watching says those are over.
  _dyld_register_func_for_add_image(loaded);
  atomic_store(&watching, YES);
}
