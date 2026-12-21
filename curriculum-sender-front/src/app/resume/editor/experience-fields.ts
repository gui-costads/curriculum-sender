import { Component, input } from '@angular/core';
import { FieldTree, FormField } from '@angular/forms/signals';
import { FieldErrors } from '../../shared/field-errors';
import { EditableExperience } from '../editable';
import { addItem, removeItem } from './list';

/** Experiences and their highlights: the material every tailoring picks from. */
@Component({
  selector: 'app-experience-fields',
  imports: [FormField, FieldErrors],
  templateUrl: './experience-fields.html',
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
export class ExperienceFields {
  readonly experiences = input.required<FieldTree<EditableExperience[]>>();

  protected add() {
    addItem(this.experiences(), {
      company: '',
      role: '',
      startDate: '',
      endDate: '',
      highlights: [''],
    });
  }
  protected remove(i: number) {
    removeItem(this.experiences(), i);
  }
  protected addHighlight(exp: FieldTree<EditableExperience>) {
    addItem(exp.highlights, '');
  }
  protected removeHighlight(exp: FieldTree<EditableExperience>, i: number) {
    removeItem(exp.highlights, i);
  }
}
