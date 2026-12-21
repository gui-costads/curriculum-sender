import { Component, input } from '@angular/core';

/**
 * The top of every page: a small kicker (where you are), the title and,
 * projected with <ng-content>, the page's own actions.
 */
@Component({
  selector: 'app-page-header',
  template: `
    <header class="page-header">
      <div>
        @if (kicker()) {
          <p class="kicker">{{ kicker() }}</p>
        }
        <h2>{{ title() }}</h2>
      </div>
      <div class="actions"><ng-content /></div>
    </header>
  `,
  styles: `
    .page-header {
      display: flex;
      flex-wrap: wrap;
      align-items: end;
      justify-content: space-between;
      gap: var(--space-3);
      padding-bottom: var(--space-3);
      margin-bottom: var(--space-4);
      border-bottom: 1px solid var(--rule-strong);
    }
    h2 {
      margin: 0;
    }
    .kicker {
      margin: 0 0 var(--space-1);
    }
    .actions {
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-3);
    }
    .actions:empty {
      display: none;
    }
  `,
})
export class PageHeader {
  readonly title = input.required<string>();
  readonly kicker = input<string>();
}
