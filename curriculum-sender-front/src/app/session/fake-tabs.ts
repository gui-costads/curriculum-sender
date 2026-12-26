/** Test double of BrowserTabs: no real channel, no real page load. */
export class FakeTabs {
  told: (string | null)[] = [];
  startedOver = 0;
  hear: (email: string | null) => void = () => undefined;

  listen(fn: (email: string | null) => void) {
    this.hear = fn;
  }

  tell(email: string | null) {
    this.told.push(email);
  }

  startOver(): unknown {
    return this.startedOver++;
  }
}
