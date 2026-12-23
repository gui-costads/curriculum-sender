import { Component, input } from '@angular/core';
import { FieldTree, FormField } from '@angular/forms/signals';
import { addItem, removeItem } from './list';

/** The highlights of one experience or project. */
@Component({
  selector: 'app-highlight-fields',
  imports: [FormField],
  template: `
    <p class="sub">Conquistas e responsabilidades</p>
    <ol class="highlights">
      @for (h of highlights(); track $index; let i = $index) {
        <li class="highlight row">
          <textarea rows="3" [attr.aria-label]="'Conquista ' + (i + 1)" [formField]="h"></textarea>
          <button type="button" class="remove-highlight btn-quiet btn-danger" (click)="remove(i)">
            Remover
          </button>
        </li>
      }
    </ol>
    <button type="button" class="add-highlight btn-quiet" (click)="add()">+ Conquista</button>
  `,
  styles: `
    .highlights {
      display: grid;
      gap: var(--space-2);
      margin: 0;
      padding: 0;
      list-style: none;
    }
  `,
})
export class HighlightFields {
  readonly highlights = input.required<FieldTree<string[]>>();

  protected add() {
    addItem(this.highlights(), '');
  }
  protected remove(i: number) {
    removeItem(this.highlights(), i);
  }
}
