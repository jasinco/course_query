---
version: 1
slug: "frontend-src-app-tsx"
primary_target: "frontend/src/App.tsx"
related_targets: []
---

# Planner page

- Scope: the whole page, in both themes, from a phone to a wide desktop
- Mode: operate
- Audience and job: NTUST students in the enrolment weeks, fitting courses into a week that already has some
- Must stay: every feature, all Chinese wording, element ids and data attributes, keyboard and screen reader use, one offline HTML file
- User's words: "restyle the color, and makes it looks good, not like an excel but a great looking dashboard"; then "I want you restyle with this theme https://chawanset.com/", and "delete the svg for each class in the left hand side list"

## Direction contract

- **THESIS:** The page is one object split in two, like the matcha set it is modelled on: courses are looked for on sage, and the week lies on moss. It refuses the white spreadsheet calendar with pastel blocks.
- **OWN-WORLD:** Two flat fields with square edges, dark moss (#2f342c) and pale sage (#b4b8a9), divided by hairlines and not by cards. Matcha is a settled course, muted pottery glazes are ranked wishes, white is only what is being tried, red only what clashes or is full. Inter's display cut at 800 for two very large figures, Azeret Mono for codes and times, Kaisei Tokumin for the seal and the days.
- **STORY:** The student sees their week, filters or paints a time, points at a result and watches it appear in white on the week, adds it, and sees it turn matcha and the credits grow.
- **FIRST VIEWPORT:** The split runs the full height. Left: round seal, name and search field; a 184px filter rail; the number of results at 64px; results as hairline rows without pictures. Right: age of the data and refresh; the seal 課表 beside the credit total at 108px; a thin bar per course; the week; the ranked wishes. Primary action: the add button in each result.
- **FORM:** Pinned by the user: the visual world of chawanset.com, a stoneware matcha set. Its palette, type and split are followed; its name, logo, pictures and wording are not used. This replaces the tiled wall, seed:52dc89355f1f7222.
- **FINISH:** "unreviewed and undocumented is unfinished; this build ends with the finish review, the verdict, DESIGN.md, and every shipping raster carrying its provenance"
