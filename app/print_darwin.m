////////////////////////////////////////////////////////////////////////////////////////////////////////////////////
//
//   Project               :   Shooterslog Logbook
//   Description           :   Logbook for recording shooting activities (Shot placement, speed and more)
//   Git REPO              :   https://github.com/georgelza/ShootersLog_Logbook
//
//   Package               :   main
//   Version               :   0.21.0
//   File                  :   print_darwin.m
//   Created               :   15 Dec 2026
//   Revised               :   15 Dec 2026 @ 10:05
//
//   The Cocoa side of printing: find the window's WKWebView and print it with our NSPrintInfo.
//
//   Functions/Types:
//       shooterslogPrint()
//       findWebView()
//       mainWebView()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>

static WKWebView *findWebView(NSView *view)
{
    if ([view isKindOfClass:[WKWebView class]]) return (WKWebView *)view;
    for (NSView *sub in view.subviews)
    {
        WKWebView *found = findWebView(sub);
        if (found) return found;
    }
    return nil;
}

static WKWebView *mainWebView(void)
{
    for (NSWindow *window in [NSApp windows])
    {
        WKWebView *view = findWebView(window.contentView);
        if (view) return view;
    }
    return nil;
}

// shooterslogPrint prints the application's page on a sheet of widthPt x heightPt points, turned to
// landscape when asked. It runs on the main queue because printing belongs to the main thread.
void shooterslogPrint(double widthPt, double heightPt, int landscape)
{
    dispatch_async(dispatch_get_main_queue(), ^{
      WKWebView *webView = mainWebView();
      if (!webView) return;
      NSPrintInfo *info = [NSPrintInfo sharedPrintInfo];
      info.paperSize = NSMakeSize(widthPt, heightPt);
      info.orientation = landscape ? NSPaperOrientationLandscape : NSPaperOrientationPortrait;
      info.horizontalPagination = NSPrintingPaginationModeAutomatic;
      info.verticalPagination = NSPrintingPaginationModeAutomatic;
      info.leftMargin = 0;
      info.rightMargin = 0;
      info.topMargin = 0;
      info.bottomMargin = 0;
      info.verticallyCentered = YES;
      info.horizontallyCentered = YES;
      NSPrintOperation *operation = [webView printOperationWithPrintInfo:info];
      [operation runOperation];
    });
}
