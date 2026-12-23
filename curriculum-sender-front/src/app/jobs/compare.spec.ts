import { Resume, TailoredContent } from '../api/api.models';
import { compareExperiences, period } from './compare';

const contact = { email: '', phone: '', location: '', links: [] };

const original: Resume = {
  name: 'Ada',
  headline: '',
  summary: '',
  contact,
  skills: [],
  experiences: [
    {
      company: 'Acme',
      role: 'Dev',
      startDate: '2022-01',
      endDate: null,
      highlights: ['Built the API', 'Cut costs by 40%'],
    },
    {
      company: 'Beta',
      role: 'Intern',
      startDate: '2020-03',
      endDate: '2021-12',
      highlights: ['Wrote tests'],
    },
  ],
  projects: [],
  education: [],
  certifications: [],
  languages: [],
};

const tailored: TailoredContent = {
  ...original,
  experiences: [
    {
      ...original.experiences[0],
      highlights: [
        { text: 'Reduced costs by 40%', source: 1 },
        { text: 'Designed the API', source: 0 },
      ],
    },
    { ...original.experiences[1], highlights: [] },
  ],
  projects: [],
};

describe('compareExperiences', () => {
  it('pairs each rewritten highlight with the original it came from', () => {
    const [acme, beta] = compareExperiences(tailored, original);

    expect(acme.highlights).toEqual([
      { text: 'Reduced costs by 40%', original: 'Cut costs by 40%' },
      { text: 'Designed the API', original: 'Built the API' },
    ]);
    expect(acme.experience.company).toBe('Acme');
    expect(beta.highlights).toEqual([]);
  });

  it('has no original when the base resume is not loaded (or the source is missing)', () => {
    expect(compareExperiences(tailored, undefined)[0].highlights[0].original).toBeNull();

    const broken: TailoredContent = {
      ...tailored,
      experiences: [{ ...tailored.experiences[0], highlights: [{ text: 'x', source: 9 }] }],
    };
    expect(compareExperiences(broken, original)[0].highlights[0].original).toBeNull();
  });
});

describe('period', () => {
  it.each([
    ['2022-01', null, '01/2022 – atual'],
    ['2020-03', '2021-12', '03/2020 – 12/2021'],
    ['2020-03', '', '03/2020'],
    ['', '', ''],
  ])('%s to %s is "%s"', (start, end, want) => {
    expect(period(start, end)).toBe(want);
  });
});
