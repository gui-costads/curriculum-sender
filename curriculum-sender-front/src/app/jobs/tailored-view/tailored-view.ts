import { Component, computed, input } from '@angular/core';
import { Resume, TailoredContent } from '../../api/api.models';
import { compareExperiences, period } from '../compare';

/**
 * Shows a TailoredResume with each rewritten highlight next to the original.
 * A "presentational" component: it receives data through inputs and fetches
 * nothing, so it is easy to test and to reuse.
 */
@Component({
  selector: 'app-tailored-view',
  templateUrl: './tailored-view.html',
  styleUrl: './tailored-view.css',
})
export class TailoredView {
  // input() makes each input a signal; computed() recalculates when they change.
  readonly tailored = input.required<TailoredContent>();
  /** The ResumeVersion it was made from; undefined while loading or if it failed. */
  readonly original = input<Resume>();

  protected readonly experiences = computed(() =>
    compareExperiences(this.tailored(), this.original()),
  );
  protected readonly period = period;
}
