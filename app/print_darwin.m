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
//   The Cocoa side of printing: find the window's WKWebView and print it with our NSPrintInfo,
//   either through the print dialog or straight to a PDF for File ▸ Save in the Report tab.
//
//   Functions/Types:
//       shooterslogPrint()
//       shooterslogSavePDF()
//       findWebView()
//       mainWebView()
//       makePrintInfo()
//       startPrint()
//
//   License:
//       See <project root>/License.md
//
////////////////////////////////////////////////////////////////////////////////////////////////////////////////////

#import <Cocoa/Cocoa.h>
#import <WebKit/WebKit.h>
#include <dispatch/dispatch.h>
#include <stdlib.h>
#include <string.h>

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

// NSPrintOperation asks its delegate this selector when the sheet or save job finishes. The
// operation and delegate are kept alive until then, one job at a time.
@interface ShooterslogPrintDelegate : NSObject
@property (nonatomic, copy) void (^completion)(BOOL success);
- (void)printOperationDidRun:(NSPrintOperation *)operation success:(BOOL)success contextInfo:(void *)contextInfo;
@end

@implementation ShooterslogPrintDelegate
- (void)printOperationDidRun:(NSPrintOperation *)operation success:(BOOL)success contextInfo:(void *)contextInfo
{
    void (^done)(BOOL) = self.completion;
    self.completion = nil;
    if (done) done(success);
}
@end

static ShooterslogPrintDelegate *activePrintDelegate = nil;

// makePrintInfo copies the shared info so a save job's settings do not leak into the next print
// dialog. widthPt/heightPt are the portrait paper in PostScript points; orientation turns it.
static NSPrintInfo *makePrintInfo(double widthPt, double heightPt, int landscape, NSURL *saveURL)
{
    NSPrintInfo *info = [[NSPrintInfo sharedPrintInfo] copy];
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
    if (saveURL)
    {
        info.jobDisposition = NSPrintSaveJob;
        info.dictionary[NSPrintJobSavingURL] = saveURL;
    }
    return info;
}

// startPrint hands the page to the web view's print operation as a sheet on its window. A print
// view with an empty frame prints blank pages; runOperation (without the window sheet) does too.
// The completion runs on the main queue after the job finishes (or is cancelled).
static BOOL startPrint(WKWebView *webView, NSPrintInfo *info, BOOL showPanels, void (^completion)(BOOL))
{
    if (!webView || !webView.window || activePrintDelegate) return NO;
    NSPrintOperation *operation = [webView printOperationWithPrintInfo:info];
    if (!operation) return NO;
    operation.showsPrintPanel = showPanels;
    operation.showsProgressPanel = showPanels;
    operation.view.frame = webView.bounds;
    ShooterslogPrintDelegate *delegate = [ShooterslogPrintDelegate new];
    delegate.completion = ^(BOOL success) {
      activePrintDelegate = nil;
      if (completion) completion(success);
    };
    activePrintDelegate = delegate;
    [operation runOperationModalForWindow:webView.window
                                 delegate:delegate
                          didRunSelector:@selector(printOperationDidRun:success:contextInfo:)
                               contextInfo:NULL];
    return YES;
}

// shooterslogPrint shows the print dialog for the window's page on a sheet of widthPt x heightPt
// points (turned to landscape when asked). It waits for the job to finish, so the caller knows
// when the page can return to its screen-only state. Returns 1 when the job ran (even if the user
// cancelled), 0 when no dialog could be started.
int shooterslogPrint(double widthPt, double heightPt, int landscape)
{
    if ([NSThread isMainThread]) return 0; // called from a Go binding goroutine
    dispatch_semaphore_t done = dispatch_semaphore_create(0);
    __block int ran = 0;
    dispatch_async(dispatch_get_main_queue(), ^{
      WKWebView *webView = mainWebView();
      NSPrintInfo *info = makePrintInfo(widthPt, heightPt, landscape, nil);
      BOOL started = startPrint(webView, info, YES, ^(BOOL success) {
        (void)success;
        ran = 1;
        dispatch_semaphore_signal(done);
      });
      if (!started) dispatch_semaphore_signal(done);
    });
    dispatch_time_t timeout = dispatch_time(DISPATCH_TIME_NOW, (int64_t)(600 * NSEC_PER_SEC));
    if (dispatch_semaphore_wait(done, timeout) != 0) return 0;
    return ran;
}

// shooterslogSavePDF writes the window's page straight to a PDF without opening the print dialog.
// It returns 1 only when the file was written; 0 on failure or timeout.
int shooterslogSavePDF(const char *path, double widthPt, double heightPt, int landscape)
{
    if (!path || !path[0] || [NSThread isMainThread]) return 0;
    NSString *savePath = [NSString stringWithUTF8String:path];
    if (!savePath) return 0;
    dispatch_semaphore_t done = dispatch_semaphore_create(0);
    __block int saved = 0;
    dispatch_async(dispatch_get_main_queue(), ^{
      WKWebView *webView = mainWebView();
      NSPrintInfo *info = makePrintInfo(widthPt, heightPt, landscape, [NSURL fileURLWithPath:savePath]);
      BOOL started = startPrint(webView, info, NO, ^(BOOL success) {
        saved = success ? 1 : 0;
        dispatch_semaphore_signal(done);
      });
      if (!started) dispatch_semaphore_signal(done);
    });
    dispatch_time_t timeout = dispatch_time(DISPATCH_TIME_NOW, (int64_t)(120 * NSEC_PER_SEC));
    if (dispatch_semaphore_wait(done, timeout) != 0) return 0;
    return saved;
}


// shooterslogPickEntryDirs opens a native folder panel that allows choosing several directories at
// once. The selected paths are returned as a NUL-separated malloc buffer (caller frees it); NULL
// means the panel was cancelled.
char *shooterslogPickEntryDirs(const char *startDir)
{
    __block NSArray<NSURL *> *paths = nil;
    dispatch_block_t work = ^{
        NSOpenPanel *panel = [NSOpenPanel openPanel];
        panel.canChooseFiles = NO;
        panel.canChooseDirectories = YES;
        panel.allowsMultipleSelection = YES;
        panel.canCreateDirectories = NO;
        panel.prompt = @"Import";
        panel.message = @"Select one or more entry data packs (folders containing logbook.json)";
        if (startDir && startDir[0] != 0) {
            panel.directoryURL = [NSURL fileURLWithPath:[NSString stringWithUTF8String:startDir]];
        }
        if ([panel runModal] == NSModalResponseOK) {
            paths = [panel.URLs copy];
        }
    };
    if ([NSThread isMainThread]) work();
    else dispatch_sync(dispatch_get_main_queue(), work);
    if (paths == nil || paths.count == 0) return NULL;
    NSMutableData *data = [NSMutableData data];
    for (NSURL *url in paths) {
        const char *p = url.path.UTF8String;
        if (!p) continue;
        [data appendBytes:p length:strlen(p)];
        char nul = 0;
        [data appendBytes:&nul length:1];
    }
    char *out = malloc(data.length);
    if (!out) return NULL;
    memcpy(out, data.bytes, data.length);
    return out;
}
