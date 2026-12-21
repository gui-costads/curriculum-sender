import { Component, input } from '@angular/core';
import { FieldTree, FormField } from '@angular/forms/signals';
import { Certification } from '../../api/api.models';
import { FieldErrors } from '../../shared/field-errors';
import { addItem, removeItem } from './list';

@Component({
  selector: 'app-certification-fields',
  imports: [FormField, FieldErrors],
  template: `
    <fieldset>
      <legend>Certificações</legend>
      @for (c of certifications(); track $index; let i = $index) {
        <div class="certification row">
          <input
            aria-label="Certificação"
            placeholder="Nome"
            data-field="name"
            [formField]="c.name"
          />
          <input
            aria-label="Emissor"
            placeholder="Emissor"
            data-field="issuer"
            [formField]="c.issuer"
          />
          <input
            aria-label="Data"
            class="date"
            placeholder="AAAA-MM"
            data-field="date"
            [formField]="c.date"
          />
          <button
            type="button"
            class="remove-certification btn-quiet btn-danger"
            (click)="remove(i)"
          >
            Remover
          </button>
          <app-field-errors [field]="c.name" />
          <app-field-errors [field]="c.date" />
        </div>
      }
      <button type="button" class="add-certification btn-quiet" (click)="add()">
        + Certificação
      </button>
    </fieldset>
  `,
})
export class CertificationFields {
  readonly certifications = input.required<FieldTree<Certification[]>>();

  protected add() {
    addItem(this.certifications(), { name: '', issuer: '', date: '' });
  }
  protected remove(i: number) {
    removeItem(this.certifications(), i);
  }
}
