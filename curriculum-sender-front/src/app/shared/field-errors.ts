import { Component, input } from '@angular/core';
import { FieldTree } from '@angular/forms/signals';

/**
 * A field's validation messages, once the Owner has touched it (or tried to
 * save). Styled by the global .field-error class.
 */
@Component({
  selector: 'app-field-errors',
  template: `
    @let state = field()();
    @if (state.touched() && state.invalid()) {
      <p class="field-error">
        @for (e of state.errors(); track $index) {
          {{ e.message }}
        }
      </p>
    }
  `,
})
export class FieldErrors {
  readonly field = input.required<FieldTree<string>>();
}
