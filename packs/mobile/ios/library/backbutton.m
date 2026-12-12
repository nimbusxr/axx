// SPDX-License-Identifier: Apache-2.0

// axx loads this library into the iOS simulators it boots (springboard.go). In an app, this part
// corrects what UIKit's accessibility says of a back button that floats over its page: the label
// and the traits Apple's test framework, and so WebDriverAgent, has the button by.
//
// A navigation bar's back button is a bar's button (_UIButtonBarButton) whose item has no title:
// UIKit's accessibility gives it no label, and of a button's traits only the one that says it
// goes back. In its navigation bar that never shows: the bar stands in for its back button with
// an element of its own (UIAccessibilityBackButtonElement), labelled with the title of the page
// the button goes back to, and a button. On an iPhone that folds, shut, the back button floats
// over the page, outside its bar (iOS 27.2): nothing stands in for it, and Apple's test
// framework has a button with no label, which no step can name.
//
// Here a back button that UIKit's accessibility gives no label is labelled as its bar labels the
// one it stands in for: with the title UIKit gives a back button to the page it goes back to
// (its navigation bar's back item's), and it is a button. A label the app gave it is left as it
// is, and nothing else changes: a back button in its bar is still not what the test framework
// reads, as the bar's element stands in for it.
//
// UIKit's accessibility is not in an app when it starts (visible.m says why): this part looks
// for it at each image the app loads, until it is there.

#import <Foundation/Foundation.h>
#import <mach-o/dyld.h>
#import <objc/message.h>
#import <objc/runtime.h>
#import <stdatomic.h>
#import <stdlib.h>
#import <string.h>

// UIAccessibilityTraitButton's value (UIKit's, which this library does not link).
static const unsigned long long traitButton = 1;

static atomic_flag correctingBack = ATOMIC_FLAG_INIT;
static atomic_bool correctedBack, watchingBack;

static id ask(id target, const char *selector) {
  SEL sel = sel_registerName(selector);
  return [target respondsToSelector:sel] ? ((id (*)(id, SEL))objc_msgSend)(target, sel) : nil;
}

// isBackButton is whether UIKit's accessibility says the view is a navigation bar's back button.
static BOOL isBackButton(id view) {
  SEL sel = sel_registerName("_accessibilityIsBackButton");
  return [view respondsToSelector:sel] && ((BOOL (*)(id, SEL))objc_msgSend)(view, sel);
}

// backTitle is the title UIKit gives a back button to the page it goes back to: the back item's,
// of the navigation bar of the navigation controller the button is in, wherever in that
// controller's view the button stands.
static NSString *backTitle(id button) {
  Class navigationController = objc_getClass("UINavigationController");
  if (navigationController == Nil) {
    return nil;
  }
  for (id view = button; view != nil; view = ask(view, "superview")) {
    id controller = ask(view, "nextResponder");
    if (![controller isKindOfClass:navigationController]) {
      continue;
    }
    id item = ask(ask(controller, "navigationBar"), "backItem");
    SEL title = sel_registerName("_backButtonTitleAllowingGenericTitles:");
    if ([item respondsToSelector:title]) {
      return ((id (*)(id, SEL, BOOL))objc_msgSend)(item, title, YES);
    }
    id given = ask(item, "backButtonTitle");
    return given != nil ? given : ask(item, "title");
  }
  return nil;
}

// ownMethod is whether the class itself has the method, and not only a class it inherits from.
static BOOL ownMethod(Class cls, SEL sel) {
  unsigned int count = 0;
  Method *methods = class_copyMethodList(cls, &count);
  BOOL own = NO;
  for (unsigned int i = 0; i < count && !own; i++) {
    own = method_getName(methods[i]) == sel;
  }
  free(methods);
  return own;
}

// correctBack puts the correction in, once, when UIKit's accessibility is in the app: it has
// given the bar's button a label and traits of its own (its category's methods, the ones it
// replaced kept by a class of its own).
static void correctBack(void) {
  if (atomic_load(&correctedBack)) {
    return;
  }
  Class button = objc_getClass("_UIButtonBarButton");
  SEL label = sel_registerName("accessibilityLabel"), traits = sel_registerName("accessibilityTraits");
  if (button == Nil || objc_getClass("___UIButtonBarButtonAccessibility_super") == Nil || !ownMethod(button, label) || !ownMethod(button, traits) ||
      atomic_flag_test_and_set(&correctingBack)) {
    return;
  }
  Method labelMethod = class_getInstanceMethod(button, label), traitsMethod = class_getInstanceMethod(button, traits);
  id (*labelOriginal)(id, SEL) = (id (*)(id, SEL))method_getImplementation(labelMethod);
  unsigned long long (*traitsOriginal)(id, SEL) = (unsigned long long (*)(id, SEL))method_getImplementation(traitsMethod);
  method_setImplementation(labelMethod, imp_implementationWithBlock(^id(id self) {
                             id given = labelOriginal(self, label);
                             if (([given isKindOfClass:[NSString class]] && [given length] > 0) || !isBackButton(self)) {
                               return given;
                             }
                             NSString *title = backTitle(self);
                             return [title isKindOfClass:[NSString class]] && title.length > 0 ? title : given;
                           }));
  method_setImplementation(traitsMethod, imp_implementationWithBlock(^unsigned long long(id self) {
                             unsigned long long given = traitsOriginal(self, traits);
                             return isBackButton(self) ? given | traitButton : given;
                           }));
  atomic_store(&correctedBack, YES);
}

// loadedBack is dyld's call for each image the app loads, as visible.m's is.
static void loadedBack(const struct mach_header *header, intptr_t slide) {
  (void)header;
  (void)slide;
  if (!atomic_load(&watchingBack) || atomic_load(&correctedBack)) {
    return;
  }
  correctBack();
  if (!atomic_load(&correctedBack)) {
    dispatch_async(dispatch_get_main_queue(), ^{
      correctBack();
    });
  }
}

__attribute__((constructor)) static void backButtons(void) {
  // Decided with C alone, as background.m says why: the library is in every process. An app here
  // is any, iOS's own too, as in visible.m.
  const char *job = getenv("XPC_SERVICE_NAME");
  if (job == NULL || strncmp(job, "UIKitApplication:", 17) != 0) {
    return;
  }
  correctBack();
  _dyld_register_func_for_add_image(loadedBack);
  atomic_store(&watchingBack, YES);
}
