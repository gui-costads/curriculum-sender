import { NgTemplateOutlet } from '@angular/common';
import { Component, computed, input } from '@angular/core';
import { Resume, TailoredContent } from '../../api/api.models';
import { ExternalLink } from '../../shared/ui/external-link';
import { ComparedHighlight, compareExperiences, compareProjects, period } from '../compare';
import { wordDiff } from '../word-diff';

const withDiff = (highlights: ComparedHighlight[]) =>
  highlights.map((h) => ({
    ...h,
    diff: h.original === null ? null : wordDiff(h.original, h.text),
  }));

/**
 * Shows a TailoredResume with each rewritten highlight next to the original.
 * A "presentational" component: it receives data through inputs and fetches
 * nothing, so it is easy to test and to reuse.
 */
@Component({
  selector: 'app-tailored-view',
  imports: [NgTemplateOutlet, ExternalLink],
  templateUrl: './tailored-view.html',
  styleUrl: './tailored-view.css',
})
export class TailoredView {
  // input() makes each input a signal; computed() recalculates when they change.
  readonly tailored = input.required<TailoredContent>();
  /** The ResumeVersion it was made from; undefined while loading or if it failed. */
  readonly original = input<Resume>();

  // Each highlight also gets its word diff, computed once per input change
  // (not on every render), and only when the original is known.
  protected readonly experiences = computed(() =>
    compareExperiences(this.tailored(), this.original()).map((e) => ({
      ...e,
      highlights: withDiff(e.highlights),
    })),
  );
  protected readonly projects = computed(() =>
    compareProjects(this.tailored(), this.original()).map((p) => ({
      ...p,
      highlights: withDiff(p.highlights),
    })),
  );
  // A template's context has no type; this gives it back.
  protected readonly asHighlights = (list: ReturnType<typeof withDiff>) => list;
  protected readonly period = period;
}
