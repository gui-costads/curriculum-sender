import { Component, input } from '@angular/core';
import { FieldTree, FormField } from '@angular/forms/signals';
import { Education } from '../../api/api.models';
import { FieldErrors } from '../../shared/field-errors';
import { addItem, removeItem } from './list';

@Component({
  selector: 'app-education-fields',
  imports: [FormField, FieldErrors],
  template: `
    <fieldset>
      <legend>Formação</legend>
      @for (ed of education(); track $index; let i = $index) {
        <div class="education item">
          <div class="field-grid">
            <div class="field">
              <label [for]="'edu-' + i + '-institution'">Instituição</label>
              <input
                [id]="'edu-' + i + '-institution'"
                data-field="institution"
                [formField]="ed.institution"
              />
              <app-field-errors [field]="ed.institution" />
            </div>
            <div class="field">
              <label [for]="'edu-' + i + '-degree'">Curso</label>
              <input [id]="'edu-' + i + '-degree'" data-field="degree" [formField]="ed.degree" />
              <app-field-errors [field]="ed.degree" />
            </div>
            <div class="field">
              <label [for]="'edu-' + i + '-start'">Início</label>
              <input
                [id]="'edu-' + i + '-start'"
                class="date"
                placeholder="AAAA-MM"
                data-field="startDate"
                [formField]="ed.startDate"
              />
              <app-field-errors [field]="ed.startDate" />
            </div>
            <div class="field">
              <label [for]="'edu-' + i + '-end'">Fim</label>
              <input
                [id]="'edu-' + i + '-end'"
                class="date"
                placeholder="AAAA-MM"
                data-field="endDate"
                [formField]="ed.endDate"
              />
              <app-field-errors [field]="ed.endDate" />
            </div>
          </div>
          <div class="item-actions">
            <button type="button" class="remove-education btn-quiet btn-danger" (click)="remove(i)">
              Remover formação
            </button>
          </div>
        </div>
      }
      <button type="button" class="add-education btn-quiet" (click)="add()">+ Formação</button>
    </fieldset>
  `,
})
export class EducationFields {
  readonly education = input.required<FieldTree<Education[]>>();

  protected add() {
    addItem(this.education(), { institution: '', degree: '', startDate: '', endDate: '' });
  }
  protected remove(i: number) {
    removeItem(this.education(), i);
  }
}
