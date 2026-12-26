// How make package builds the program for Windows and Linux. The fields are those of mygo:
// https://github.com/egoist/mygo/blob/v1.0.0-beta.16/docs/configuration.md
const windows = process.env.TARGET?.startsWith('windows/');
const title = '臺科大課程查詢';

export default {
  // Windows names the program after this, and people type that name in a terminal. Everywhere else it is only read.
  name: windows ? 'course-query' : title,
  slug: 'course-query',
  identifier: 'io.github.jasinco.coursequery',
  copyright: '© 2026 Jasinco',
  publisher: 'Jasinco',
  license: 'MIT',
  icon: 'assets/icon.png',
  out: 'build',
  resources: ['README.md', 'API.md', 'LICENSE', 'assets', 'build/THIRD-PARTY.txt'],
  // Only for the language of the installer: make package writes an empty catalog there.
  i18n: {dir: 'build/locales', source: 'zh-Hant'},
  windows: {displayName: title},
  linux: {
    maintainer: 'Jasinco <jasinco@users.noreply.github.com>',
    comment: '搜尋臺科大的課程、排課表，並安排志願序',
    categories: ['Education'],
    command: 'course-query',
    formats: ['deb', 'rpm', 'pkgbuild'],
  },
};
