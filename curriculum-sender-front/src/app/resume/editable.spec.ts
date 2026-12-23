import { Resume } from '../api/api.models';
import { EditableResume, emptyResume, fromEditable, toEditable, sameResume } from './editable';

const saved: Resume = {
  name: 'Ada',
  headline: 'Dev',
  summary: '',
  contact: {
    email: 'ada@example.com',
    phone: '',
    location: '',
    links: [{ label: 'GitHub', url: 'https://github.com/ada' }],
  },
  skills: ['Go', 'SQL'],
  experiences: [
    {
      company: 'Acme',
      role: 'Dev',
      startDate: '2022-01',
      endDate: null,
      highlights: ['Built the API'],
    },
    { company: 'Beta', role: 'Intern', startDate: '2020-01', endDate: '2021-12', highlights: [] },
  ],
  projects: [{ name: 'Engine', url: 'https://github.com/ada/engine', highlights: ['Wrote it'] }],
  education: [{ institution: 'USP', degree: 'BSc', startDate: '2016-01', endDate: '2020-12' }],
  certifications: [{ name: 'CKA', issuer: 'CNCF', date: '2023-05' }],
  languages: [{ name: 'English', level: 'Fluent' }],
};

describe('toEditable / fromEditable', () => {
  // Form fields hold text: a current job (endDate null) is an empty end date.
  it('turns a current job into an empty end date and back', () => {
    const editable = toEditable(saved);
    expect(editable.experiences[0].endDate).toBe('');
    expect(editable.experiences[1].endDate).toBe('2021-12');

    expect(fromEditable(editable)).toEqual(saved);
  });

  it('copies, so editing the form never changes the loaded resume', () => {
    const editable = toEditable(saved);
    editable.experiences[0].highlights.push('new');
    editable.contact.links[0].url = 'changed';
    expect(saved.experiences[0].highlights).toEqual(['Built the API']);
    expect(saved.contact.links[0].url).toBe('https://github.com/ada');
  });

  // An empty highlight would be saved as a "fact" and an empty skill is
  // rejected by the API: blank list items are dropped, text is trimmed.
  it('drops blank list items and trims text', () => {
    const editable: EditableResume = {
      ...toEditable(saved),
      name: '  Ada  ',
      skills: ['Go', '  ', ''],
      contact: {
        ...saved.contact,
        links: [
          { label: '', url: ' ' },
          { label: ' Site ', url: ' https://ada.dev ' },
        ],
      },
      experiences: [
        {
          company: ' Acme ',
          role: 'Dev',
          startDate: '2022-01',
          endDate: ' ',
          highlights: ['  ', ' Built it '],
        },
      ],
    };

    const out = fromEditable(editable);

    expect(out.name).toBe('Ada');
    expect(out.skills).toEqual(['Go']);
    expect(out.contact.links).toEqual([{ label: 'Site', url: 'https://ada.dev' }]);
    expect(out.experiences).toEqual([
      {
        company: 'Acme',
        role: 'Dev',
        startDate: '2022-01',
        endDate: null,
        highlights: ['Built it'],
      },
    ]);
  });

  it('starts from an empty resume', () => {
    const empty = emptyResume();
    expect(empty.name).toBe('');
    expect(empty.experiences).toEqual([]);
    expect(empty.contact.links).toEqual([]);
  });
});

// What counts as an unsaved change: only what saving would actually change.
describe('sameResume', () => {
  const base = () => toEditable(saved);

  it('is the same after a copy', () => {
    expect(sameResume(base(), base())).toBe(true);
  });

  it('ignores what saving drops: spaces around text and blank items', () => {
    const edited = base();
    edited.name = '  ' + edited.name + ' ';
    edited.skills = [...edited.skills, ''];

    expect(sameResume(edited, base())).toBe(true);
  });

  it('sees a real change', () => {
    const edited = base();
    edited.skills = [...edited.skills, 'Rust'];

    expect(sameResume(edited, base())).toBe(false);
  });
});

describe('projects in the editor', () => {
  it('trims projects and drops their blank highlights', () => {
    const editable: EditableResume = {
      ...toEditable(saved),
      projects: [{ name: ' Engine ', url: ' ', highlights: ['Wrote it ', ' '] }],
    };
    expect(fromEditable(editable).projects).toEqual([
      { name: 'Engine', url: '', highlights: ['Wrote it'] },
    ]);
  });
});
