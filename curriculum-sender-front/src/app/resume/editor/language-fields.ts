import { Component, input } from '@angular/core';
import { FieldTree, FormField } from '@angular/forms/signals';
import { Language } from '../../api/api.models';
import { addItem, removeItem } from './list';

@Component({
  selector: 'app-language-fields',
  imports: [FormField],
  template: `
    <fieldset>
      <legend>Idiomas</legend>
      @for (l of languages(); track $index; let i = $index) {
        <div class="language row">
          <input aria-label="Idioma" placeholder="Inglês" data-field="name" [formField]="l.name" />
          <input
            aria-label="Nível"
            placeholder="Fluente"
            data-field="level"
            [formField]="l.level"
          />
          <button type="button" class="remove-language btn-quiet btn-danger" (click)="remove(i)">
            Remover
          </button>
        </div>
      }
      <button type="button" class="add-language btn-quiet" (click)="add()">+ Idioma</button>
    </fieldset>
  `,
})
export class LanguageFields {
  readonly languages = input.required<FieldTree<Language[]>>();

  protected add() {
    addItem(this.languages(), { name: '', level: '' });
  }
  protected remove(i: number) {
    removeItem(this.languages(), i);
  }
}
