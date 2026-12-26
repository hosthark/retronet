#import <Cocoa/Cocoa.h>
#include "_cgo_export.h"

static void message(NSString *title, NSString *detail) {
    [NSApp activateIgnoringOtherApps:YES];
    NSAlert *alert = [[NSAlert new] autorelease];
    alert.messageText = title;
    alert.informativeText = detail;
    [alert runModal];
}

@interface RetroMenu : NSObject
@property(strong) NSStatusItem *item;
@property(strong) NSMenuItem *toggle;
@property(strong) NSMenuItem *pages;
@property BOOL connected;
@end

@implementation RetroMenu
- (void)refresh {
    self.item.button.title = self.connected ? @"RetroNet: Web" : @"RetroNet: LAN";
    self.toggle.title = self.connected ? @"Disconnect Web Reader" : @"Connect Web Reader";
    self.pages.title = [NSString stringWithFormat:@"Approved pages: %lu / 32", (unsigned long)pageCount()];
}
- (void)addPage:(id)sender {
    [NSApp activateIgnoringOtherApps:YES];
    NSAlert *alert = [[NSAlert new] autorelease];
    alert.messageText = @"Approve one public page";
    alert.informativeText = @"Enter a public HTTPS URL without parameters. While connected, any local client can read this page. Never enter a private link or a secret. Approvals expire on quit.";
    NSTextField *field = [[[NSTextField alloc] initWithFrame:NSMakeRect(0,0,360,24)] autorelease];
    field.placeholderString = @"https://example.org/";
    alert.accessoryView = field;
    [alert addButtonWithTitle:@"Approve"];
    [alert addButtonWithTitle:@"Cancel"];
    alert.window.initialFirstResponder = field;
    if ([alert runModal] != NSAlertFirstButtonReturn) return;
    NSString *value = field.stringValue;
    if (!approvePage((char *)value.UTF8String)) {
        message(@"Page not approved", @"Use an exact HTTPS address with a simple path, no query, fragment, port or credentials. The limit is 32 pages.");
        return;
    }
    [self refresh];
}
- (void)switchReader:(id)sender {
    if (self.connected) disconnectReader(0);
    else if (!connectReader()) {
        message(@"No approved pages", @"Approve a public page first. The local portal stays online.");
        return;
    }
    self.connected = !self.connected;
    [self refresh];
}
- (void)clearPages:(id)sender {
    disconnectReader(1);
    self.connected = NO;
    [self refresh];
}
- (void)help:(id)sender {
    message(@"RetroNet local portal", @"Set the guest HTTP proxy to 127.0.0.1 port 18998 and open http://retronet.test/ in the guest. Refresh after connecting. Only approved pages are translated to text.\n\nRetroNet is not a firewall. Keep direct guest networking disabled and enforce isolation separately.");
}
- (void)quit:(id)sender {
    [NSApp stop:nil];
    [NSApp postEvent:[NSEvent otherEventWithType:NSEventTypeApplicationDefined location:NSZeroPoint modifierFlags:0 timestamp:0 windowNumber:0 context:nil subtype:0 data1:0 data2:0] atStart:YES];
}
- (void)start {
    self.item = [[NSStatusBar systemStatusBar] statusItemWithLength:NSVariableStatusItemLength];
    NSMenu *menu = [[NSMenu new] autorelease];
    [menu addItemWithTitle:@"Local Portal & Setup…" action:@selector(help:) keyEquivalent:@""];
    [menu addItem:NSMenuItem.separatorItem];
    self.pages = [menu addItemWithTitle:@"" action:nil keyEquivalent:@""];
    [menu addItemWithTitle:@"Approve Page…" action:@selector(addPage:) keyEquivalent:@""];
    self.toggle = [menu addItemWithTitle:@"" action:@selector(switchReader:) keyEquivalent:@""];
    [menu addItemWithTitle:@"Disconnect & Clear Pages" action:@selector(clearPages:) keyEquivalent:@""];
    [menu addItem:NSMenuItem.separatorItem];
    [menu addItemWithTitle:@"Quit RetroNet" action:@selector(quit:) keyEquivalent:@"q"];
    for (NSMenuItem *entry in menu.itemArray) if (entry.action) entry.target = self;
    self.item.menu = menu;
    [self refresh];
}
@end

void runMenu(int available) {
    @autoreleasepool {
        [NSApplication sharedApplication];
        [NSApp setActivationPolicy:NSApplicationActivationPolicyAccessory];
        if (!available) {
            message(@"RetroNet could not start", @"The local proxy port is unavailable. No alternate address was opened.");
            return;
        }
        RetroMenu *menu = [RetroMenu new];
        [menu start];
        [NSApp run];
        [menu release];
    }
}
