import { FieldTree } from '@angular/forms/signals';

// A form's lists are arrays in its model. Writing the list field's value
// writes the model, and the form adds or drops the item's fields by itself.
export function addItem<T>(list: FieldTree<T[]>, item: T): void {
  list().value.update((items) => [...items, item]);
}

export function removeItem<T>(list: FieldTree<T[]>, index: number): void {
  list().value.update((items) => items.filter((_, i) => i !== index));
}
