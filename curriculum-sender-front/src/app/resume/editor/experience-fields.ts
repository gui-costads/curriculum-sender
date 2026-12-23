import { Component, input } from '@angular/core';
import { FieldTree, FormField } from '@angular/forms/signals';
import { FieldErrors } from '../../shared/field-errors';
import { EditableExperience } from '../editable';
import { HighlightFields } from './highlight-fields';
import { addItem, removeItem } from './list';

/** Experiences and their highlights: the material every tailoring picks from. */
@Component({
  selector: 'app-experience-fields',
  imports: [FormField, FieldErrors, HighlightFields],
  templateUrl: './experience-fields.html',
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
}
