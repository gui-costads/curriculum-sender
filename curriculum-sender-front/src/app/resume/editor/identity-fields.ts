import { Component, input } from '@angular/core';
import { FieldTree, FormField } from '@angular/forms/signals';
import { FieldErrors } from '../../shared/field-errors';
import { EditableResume } from '../editable';
import { addItem, removeItem } from './list';

/** Name, headline, summary and contact: copied unchanged into every tailored resume. */
@Component({
  selector: 'app-identity-fields',
  imports: [FormField, FieldErrors],
  templateUrl: './identity-fields.html',
})
export class IdentityFields {
  readonly resume = input.required<FieldTree<EditableResume>>();

  protected addLink() {
    addItem(this.resume().contact.links, { label: '', url: '' });
  }
  protected removeLink(i: number) {
    removeItem(this.resume().contact.links, i);
  }
}
