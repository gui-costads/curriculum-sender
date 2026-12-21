import { Component, input } from '@angular/core';

/**
 * Something went wrong: one message for people and, when the API sent them,
 * the details (validation messages, Fabrication violations). role="alert"
 * makes screen readers announce it as soon as it appears.
 */
@Component({
  selector: 'app-problem-box',
  template: `
    <div role="alert" class="notice notice-problem">
      <p>{{ message() }}</p>
      @if (details().length) {
        <ul>
          @for (d of details(); track $index) {
            <li>{{ d }}</li>
          }
        </ul>
      }
    </div>
  `,
})
export class ProblemBox {
  readonly message = input.required<string>();
  readonly details = input<readonly string[]>([]);
}
