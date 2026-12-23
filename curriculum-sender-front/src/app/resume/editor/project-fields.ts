import { Component, input } from '@angular/core';
import { FieldTree, FormField } from '@angular/forms/signals';
import { Project } from '../../api/api.models';
import { FieldErrors } from '../../shared/field-errors';
import { HighlightFields } from './highlight-fields';
import { addItem, removeItem } from './list';

/** What the Owner built outside the listed jobs. */
@Component({
  selector: 'app-project-fields',
  imports: [FormField, FieldErrors, HighlightFields],
  template: `
    <fieldset>
      <legend>Projetos</legend>
      <p class="hint">Pessoais, acadêmicos ou open source: o que você fez fora dos empregos.</p>
      @for (p of projects(); track $index; let i = $index) {
        <div class="project item">
          <div class="field-grid">
            <div class="field">
              <label [for]="'project-' + i + '-name'">Nome</label>
              <input [id]="'project-' + i + '-name'" data-field="name" [formField]="p.name" />
              <app-field-errors [field]="p.name" />
            </div>
            <div class="field">
              <label [for]="'project-' + i + '-url'">Link <span class="hint">opcional</span></label>
              <input
                [id]="'project-' + i + '-url'"
                type="url"
                placeholder="https://"
                data-field="url"
                [formField]="p.url"
              />
              <app-field-errors [field]="p.url" />
            </div>
          </div>
          <app-highlight-fields [highlights]="p.highlights" />
          <div class="item-actions">
            <button type="button" class="remove-project btn-quiet btn-danger" (click)="remove(i)">
              Remover projeto
            </button>
          </div>
        </div>
      }
      <button type="button" class="add-project btn-quiet" (click)="add()">+ Projeto</button>
    </fieldset>
  `,
})
export class ProjectFields {
  readonly projects = input.required<FieldTree<Project[]>>();

  protected add() {
    addItem(this.projects(), { name: '', url: '', highlights: [''] });
  }
  protected remove(i: number) {
    removeItem(this.projects(), i);
  }
}
