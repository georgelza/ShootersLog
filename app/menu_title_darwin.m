////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   ShootersLog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   main
//   Version               :   0.21.0
//   File                  :   menu_title_darwin.m
//   Created               :   20 Dec 2026
//   Revised               :   20 Dec 2026 @ 13:30
//
//   The Cocoa side of keeping the application menu item "Preferences…" instead of the automatic
//   "Settings…" title AppKit applies when built with the macOS 13+ SDK.
//
//   Functions/Types:
//       shooterslogFixPreferencesMenu()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

#import <Cocoa/Cocoa.h>
#import <objc/runtime.h>
#include <dispatch/dispatch.h>

// macOS 13+ rewrites the application's "Preferences…" item to "Settings…" (and gives it a gear
// icon) in -[NSApplication _updateSettingsMenuItemIfNeeded]. Replacing that private method with a
// no-op in this process keeps the title our menu declares. If a future system lacks the selector,
// the reset below still restores the title after the window is ready.
__attribute__((constructor)) static void shooterslogDisableSettingsMenuRewrite(void)
{
    Class appClass = [NSApplication class];
    SEL sel = NSSelectorFromString(@"_updateSettingsMenuItemIfNeeded");
    Method method = class_getInstanceMethod(appClass, sel);
    if (!method) return;
    IMP noop = imp_implementationWithBlock(^(id self) { (void)self; });
    class_replaceMethod(appClass, sel, noop, method_getTypeEncoding(method));
}

void shooterslogFixPreferencesMenu(void)
{
    dispatch_async(dispatch_get_main_queue(), ^{
        NSMenu *mainMenu = [NSApp mainMenu];
        if (!mainMenu) return;
        for (NSMenuItem *top in mainMenu.itemArray) {
            NSMenu *sub = top.submenu;
            if (!sub) continue;
            for (NSMenuItem *item in sub.itemArray) {
                NSString *title = item.title ?: @"";
                BOOL isPreferencesKey = [item.keyEquivalent isEqualToString:@","];
                BOOL isRewritten = [title isEqualToString:@"Settings…"] ||
                                   [title isEqualToString:@"Settings..."] ||
                                   [title isEqualToString:@"Preferences…"] ||
                                   [title isEqualToString:@"Preferences..."];
                if (isPreferencesKey || isRewritten) {
                    item.title = @"Preferences…";
                    item.image = nil;
                }
            }
        }
    });
}
