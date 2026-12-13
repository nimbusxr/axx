// SPDX-License-Identifier: Apache-2.0

// axx loads this library into the iOS simulators it boots (springboard.go). In an app, this part
// keeps the on-screen keyboard up while a step types, as it is while a person types.
//
// XCTest, and so WebDriverAgent, types as a keyboard plugged into the simulator does. The app's
// keyboard (UIKeyboardImpl) hears that a keyboard was plugged in (its
// hardwareKeyboardAvailabilityChanged) and puts the on-screen one away for it: automatic
// minimization, which that turns on. About a second after the text, it hears that the keyboard is
// gone and brings the on-screen one back, and what stands over it slides up with it, as a sheet
// does on an iPad. iOS takes no notice of a tap while it slides: a step's tap on a sheet's button
// just after one of the sheet's fields was filled was lost (iOS 27.2, an iPad (A16): 10 taps of
// 10), and nothing a step can see before it taps says the slide is coming. WebDriverAgent turns
// automatic minimization off when a session asks it to (forceSimulatorSoftwareKeyboardPresence,
// which axx asks for), but in its own process only: not in the app's.
//
// Here the app's keyboard keeps automatic minimization off, whatever turns it on: the on-screen
// keyboard stays up while a step types, and nothing moves after.

#import <Foundation/Foundation.h>
#import <objc/message.h>
#import <objc/runtime.h>
#import <stdlib.h>
#import <string.h>

__attribute__((constructor)) static void keepKeyboard(void) {
  // Decided with C alone, as background.m says why: the library is in every process. An app here
  // is any, iOS's own too.
  const char *job = getenv("XPC_SERVICE_NAME");
  if (job == NULL || strncmp(job, "UIKitApplication:", 17) != 0) {
    return;
  }
  // UIKit is in an app from its start, with its keyboard: the app is linked with it.
  Class keyboard = objc_getClass("UIKeyboardImpl");
  SEL set = sel_registerName("setAutomaticMinimizationEnabled:");
  Method method = keyboard != Nil ? class_getInstanceMethod(keyboard, set) : NULL;
  if (method == NULL) {
    return;
  }
  void (*original)(id, SEL, BOOL) = (void (*)(id, SEL, BOOL))method_getImplementation(method);
  method_setImplementation(method, imp_implementationWithBlock(^(id self, BOOL enabled) {
                             (void)enabled;
                             original(self, set, NO);
                           }));
}
