"use strict";

const main = document.getElementById("main");
const nav = document.getElementById("nav");
let lessons = [];
let folder = "";
let progress = {};
let leavePage = null; // called before the next page is drawn

// ---- helpers ----

// element builds a node. Course text is HTML from this repository and goes
// through `html`; anything a program printed goes through `text`.
function element(tag, options = {}, ...children) {
  const node = document.createElement(tag);
  const { text, html, on, ...attributes } = options;
  if (text !== undefined) node.textContent = text;
  if (html !== undefined) node.innerHTML = html;
  for (const [event, handler] of Object.entries(on || {})) node.addEventListener(event, handler);
  for (const [name, value] of Object.entries(attributes)) {
    if (value === true) node.setAttribute(name, "");
    else if (value !== false && value != null) node.setAttribute(name, value);
  }
  node.append(...children.filter(Boolean));
  return node;
}

function button(text, handler, primary) {
  return element("button", { text, type: "button", class: primary ? "primary" : null, on: { click: handler } });
}

async function api(method, path, body) {
  const response = await fetch("/api/" + path, {
    method,
    headers: method === "GET" ? {} : { "Content-Type": "application/json" },
    body: method === "GET" ? undefined : JSON.stringify(body || {}),
  });
  if (!response.ok) {
    const failure = new Error((await response.text()).trim());
    failure.status = response.status;
    throw failure;
  }
  return response.json();
}

// ---- progress ----

function record(slug) {
  progress.lessons[slug] ||= { failures: 0, hints: 0 };
  return progress.lessons[slug];
}
const isDone = (lesson) => Boolean(progress.lessons[lesson.slug]?.done);
const isKnown = (lesson) => isDone(lesson) || Boolean(progress.lessons[lesson.slug]?.skipped);
const doneCount = () => lessons.filter(isDone).length;
const nextLesson = () => lessons.find((lesson) => !isKnown(lesson));

let saving = Promise.resolve();
function saveProgress() {
  const snapshot = structuredClone(progress);
  saving = saving.then(() => api("PUT", "progress", snapshot)).catch((failure) => {
    alert("Your progress could not be saved: " + failure.message);
  });
  drawNav();
}

// A missed question returns after one more lesson. It leaves the list after
// two correct reviews in a row.
function recordAnswer(id, correct, reviewing) {
  const entry = progress.review[id];
  if (!correct) progress.review[id] = { due: doneCount() + (reviewing ? 0 : 1), streak: 0 };
  else if (entry && reviewing) {
    if (entry.streak >= 1) delete progress.review[id];
    else progress.review[id] = { due: doneCount() + 2, streak: 1 };
  }
  saveProgress();
}

function dueReviews() {
  const finished = doneCount() === lessons.length;
  return Object.entries(progress.review)
    .filter(([, entry]) => finished || entry.due <= doneCount())
    .map(([id]) => {
      const [slug, index] = id.split("#");
      const lesson = lessons.find((candidate) => candidate.slug === slug);
      return { id, lesson, question: lesson?.quiz[Number(index)] };
    })
    .filter((item) => item.question);
}

// ---- navigation ----

function drawNav() {
  const here = location.hash.slice(1);
  const link = (target, text, mark) =>
    element("a", { href: "#" + target, "aria-current": here === target ? "page" : null },
      element("span", { class: "mark", text: mark || "" }), element("span", { text }));
  const due = dueReviews().length;
  nav.replaceChildren(link("", "Overview"), link("review", due ? `Review (${due} due)` : "Review"));
  let stage = "";
  for (const lesson of lessons) {
    if (lesson.stage !== stage) {
      stage = lesson.stage;
      nav.append(element("h2", { text: stage }));
    }
    const item = link(lesson.slug, lesson.title, isDone(lesson) ? "✓" : isKnown(lesson) ? "–" : "");
    if (isKnown(lesson)) item.append(element("span", { class: "soft", text: isDone(lesson) ? "" : "skipped" }));
    nav.append(item);
  }
}

async function route() {
  if (leavePage) await leavePage();
  leavePage = null;
  const target = location.hash.slice(1);
  main.replaceChildren();
  window.scrollTo(0, 0);
  drawNav();
  const lesson = lessons.find((candidate) => candidate.slug === target);
  if (lesson) await drawLesson(lesson);
  else if (target === "review") drawReview();
  else if (target === "placement") drawPlacement();
  else drawOverview();
}

// ---- pages ----

function drawOverview() {
  const next = nextLesson();
  const fresh = !lessons.some(isKnown);
  main.append(element("h1", { text: "Learn Go, from first functions to the runtime" }));
  main.append(element("p", { class: "soft", text: `${doneCount()} of ${lessons.length} lessons done` }));

  const due = dueReviews().length;
  if (due) {
    main.append(element("div", { class: "note" },
      element("p", { text: `${due === 1 ? "One question you missed is" : due + " questions you missed are"} due for another look.` }),
      element("a", { href: "#review", text: "Review now" })));
  }
  if (next) {
    main.append(element("p", { html: `${fresh ? "Start with" : "Next up:"} <strong>${next.title}</strong>. ${next.summary}` }));
    const row = element("div", { class: "row" }, button(fresh ? "Start at the beginning" : "Continue", () => { location.hash = next.slug; }, true));
    if (doneCount() === 0) row.append(button("Find my starting point", () => { location.hash = "placement"; }));
    main.append(row);
  } else {
    main.append(element("p", { text: "You have been through the whole course. Your scratchpad is a good place to go next." }));
  }

  const table = element("table");
  for (const lesson of lessons) {
    table.append(element("tr", {},
      element("td", {}, element("a", { href: "#" + lesson.slug, text: lesson.title })),
      element("td", { class: "soft", html: lesson.summary })));
  }
  main.append(element("h2", { text: "All lessons" }), table);
}

function questionBox(question, onAnswer, allowUnsure) {
  const name = "q" + Math.random().toString(36).slice(2);
  const box = element("fieldset", {}, element("legend", { html: question.ask }));
  question.options.forEach((option, index) => {
    box.append(element("label", {}, element("input", { type: "radio", name, value: index }), element("span", { html: option })));
  });
  if (allowUnsure) {
    box.append(element("label", {}, element("input", { type: "radio", name, value: -1 }), element("span", { text: "I don’t know yet" })));
  }
  const feedback = element("div", { "aria-live": "polite" });
  const answer = button("Answer", () => {
    const picked = box.querySelector("input:checked");
    if (!picked) {
      feedback.replaceChildren(element("p", { text: "Pick an answer first." }));
      return;
    }
    const correct = Number(picked.value) === question.answer;
    answer.remove();
    box.querySelectorAll("input").forEach((input) => { input.disabled = true; });
    feedback.replaceChildren(element("p", {
      html: `<strong class="${correct ? "good" : "bad"}">${correct ? "Correct." : `The answer is: ${question.options[question.answer]}.`}</strong> ${question.why}`,
    }));
    onAnswer(correct, feedback);
  });
  box.append(element("div", { class: "row" }, answer), feedback);
  return box;
}

function drawReview() {
  main.append(element("h1", { text: "Review" }));
  const due = dueReviews();
  const waiting = Object.keys(progress.review).length - due.length;
  if (!due.length) {
    main.append(element("p", {
      text: waiting ? `Nothing is due. ${waiting} missed question${waiting === 1 ? "" : "s"} will come back after you finish more lessons.`
        : "Nothing to review. Quiz questions you miss will show up here.",
    }));
    return;
  }
  for (const { id, lesson, question } of due) {
    main.append(element("p", { class: "soft" }, "From ", element("a", { href: "#" + lesson.slug, text: lesson.title })));
    main.append(questionBox(question, (correct) => recordAnswer(id, correct, true)));
  }
}

// Placement asks one question per lesson and stops at the second miss.
function drawPlacement() {
  main.append(element("h1", { text: "Find your starting point" }));
  main.append(element("p", { text: "One question per lesson, getting harder. It stops after two misses and suggests where to begin." }));
  const area = element("div");
  main.append(area);
  let index = 0;
  let firstMiss = -1;
  let misses = 0;

  function finish() {
    const start = firstMiss < 0 ? lessons.length - 1 : firstMiss;
    area.replaceChildren(
      element("p", { html: `Start with <strong>${lessons[start].title}</strong>.` }),
      element("p", { class: "soft", text: start ? "Earlier lessons will be marked as skipped. You can open them at any time." : "" }),
      element("div", { class: "row" },
        button("Start there", () => {
          lessons.slice(0, start).forEach((lesson) => { if (!isDone(lesson)) record(lesson.slug).skipped = true; });
          saveProgress();
          location.hash = lessons[start].slug;
        }, true),
        button("Start at the beginning", () => { location.hash = lessons[0].slug; })));
  }
  function ask() {
    const lesson = lessons[index];
    area.replaceChildren(
      element("p", { class: "soft", text: `Question ${index + 1}: ${lesson.title}` }),
      questionBox(lesson.quiz[0], (correct, feedback) => {
        if (!correct) {
          misses++;
          if (firstMiss < 0) firstMiss = index;
        }
        index++;
        const over = misses >= 2 || index === lessons.length;
        const more = button(over ? "See my starting point" : "Next question", over ? finish : ask, true);
        feedback.append(more);
        more.focus();
      }, true));
  }
  ask();
}

// ---- lesson page ----

function editor(code, label) {
  const area = element("textarea", { spellcheck: "false", autocapitalize: "off", autocomplete: "off", "aria-label": label });
  area.value = code;
  area.rows = Math.min(32, code.split("\n").length + 1);
  let tabInserts = true;
  area.addEventListener("focus", () => { tabInserts = true; });
  area.addEventListener("keydown", (event) => {
    if (event.key === "Escape") tabInserts = false; // lets keyboard users tab out
    else if (event.key === "Tab" && !event.shiftKey && tabInserts) {
      event.preventDefault();
      document.execCommand("insertText", false, "\t");
    } else if (event.key === "Enter" && !event.metaKey && !event.ctrlKey) {
      event.preventDefault();
      const line = area.value.slice(0, area.selectionStart).split("\n").pop();
      const indent = line.match(/^\t*/)[0] + (/[{(]\s*$/.test(line) ? "\t" : "");
      document.execCommand("insertText", false, "\n" + indent);
    }
  });
  return area;
}

function onCommandEnter(area, action) {
  area.addEventListener("keydown", (event) => {
    if (event.key === "Enter" && (event.metaKey || event.ctrlKey)) {
      event.preventDefault();
      action();
    }
  });
}

function makeRunnable(pre) {
  const original = pre.textContent.trim() + "\n";
  const area = editor(original, "Example code");
  const output = element("pre", { class: "output", hidden: true, "aria-live": "polite" });
  const run = button("Run", async () => {
    run.disabled = true;
    output.hidden = false;
    output.textContent = "Running…";
    try {
      const result = await api("POST", "run", { code: area.value, mode: pre.dataset.mode || "" });
      output.textContent = result.output || "(no output)";
    } catch (failure) {
      output.textContent = "Could not reach the tutorial server: " + failure.message;
    }
    run.disabled = false;
  });
  onCommandEnter(area, () => run.click());
  const undo = button("Restore", () => { area.value = original; output.hidden = true; });
  pre.replaceWith(element("div", { class: "snippet" }, area, element("div", { class: "row" }, run, undo), output));
}

async function drawLesson(lesson) {
  const state = record(lesson.slug);
  const position = lessons.indexOf(lesson);

  main.append(element("p", { class: "soft", text: `${lesson.stage} · lesson ${position + 1} of ${lessons.length}` }));
  main.append(element("h1", { text: lesson.title }));
  const body = element("div", { html: lesson.body });
  body.querySelectorAll("pre.run").forEach(makeRunnable);
  main.append(body);

  main.append(element("h2", { text: "Check yourself" }));
  lesson.quiz.forEach((question, index) => {
    main.append(questionBox(question, (correct) => recordAnswer(`${lesson.slug}#${index}`, correct, false)));
  });

  main.append(element("h2", { text: "Exercise" }), element("div", { html: lesson.task }));
  let base;
  try {
    base = (await api("GET", `lessons/${lesson.slug}/code`)).code;
  } catch (failure) {
    main.append(element("p", { class: "bad", text: "Could not load the exercise: " + failure.message }));
    return;
  }
  if (location.hash.slice(1) !== lesson.slug) return;

  const area = editor(base, "Exercise code");
  const status = element("div", { "aria-live": "polite" });
  const help = element("div");
  const isDirty = () => area.value !== base;

  async function save() {
    if (!isDirty()) return true;
    const code = area.value;
    try {
      await api("PUT", `lessons/${lesson.slug}/code`, { code, base });
    } catch (failure) {
      if (failure.status !== 409) throw failure;
      if (!confirm("exercise.go was also changed outside this page. OK keeps this page’s version. Cancel loads the version on disk.")) {
        await reload();
        return false;
      }
      await api("PUT", `lessons/${lesson.slug}/code`, { code, base, force: true });
    }
    base = code;
    return true;
  }
  async function reload() {
    base = (await api("GET", `lessons/${lesson.slug}/code`)).code;
    area.value = base;
  }
  async function onFocus() {
    if (!isDirty()) await reload().catch(() => {});
  }
  window.addEventListener("focus", onFocus);
  leavePage = async () => {
    window.removeEventListener("focus", onFocus);
    await save().catch((failure) => alert("Your exercise could not be saved: " + failure.message));
  };

  function drawHelp() {
    help.replaceChildren();
    lesson.hints.slice(0, state.hints).forEach((hint, index) => {
      help.append(element("div", { class: "note" }, element("p", { html: `<strong>Hint ${index + 1}.</strong> ${hint}` })));
    });
    const row = element("div", { class: "row" });
    if (state.hints < lesson.hints.length) {
      row.append(button(state.hints ? "Another hint" : "Give me a hint", () => { state.hints++; saveProgress(); drawHelp(); }));
    } else {
      const show = button("Show a solution", async () => {
        const { code } = await api("GET", `lessons/${lesson.slug}/solution`);
        show.remove();
        help.append(element("p", { text: "One way to do it:" }), element("pre", { text: code }));
      });
      row.append(show);
    }
    help.append(row);
    if (!state.done && state.failures >= 3 && lesson.revisit?.length) {
      const note = element("p", {}, "Stuck? This exercise builds on ");
      lesson.revisit.forEach((slug, index) => {
        if (index) note.append(" and ");
        note.append(element("a", { href: "#" + slug, text: lessons.find((candidate) => candidate.slug === slug).title }));
      });
      note.append(".");
      help.append(element("div", { class: "note" }, note));
    }
  }

  function showNext() {
    const next = nextLesson();
    const due = dueReviews().length;
    const row = element("div", { class: "row" });
    if (due) row.append(button(`Review ${due} missed question${due === 1 ? "" : "s"}`, () => { location.hash = "review"; }));
    if (next) row.append(button("Next: " + next.title, () => { location.hash = next.slug; }, true));
    else row.append(button("Back to the overview", () => { location.hash = ""; }, true));
    status.append(row);
  }

  const check = button("Check my code", async () => {
    check.disabled = true;
    status.replaceChildren(element("p", { text: "Checking…" }));
    try {
      if (!(await save())) {
        status.replaceChildren(element("p", { text: "Loaded the version from disk. Check again when you are ready." }));
        return;
      }
      const result = await api("POST", `lessons/${lesson.slug}/check`);
      if (result.passed) {
        state.done = true;
        status.replaceChildren(element("p", { class: "good", html: "<strong>All tests pass.</strong>" }));
        saveProgress();
        showNext();
      } else {
        state.failures++;
        if (state.failures === 2 && state.hints === 0) state.hints = 1;
        saveProgress();
        status.replaceChildren(element("p", { class: "bad", html: "<strong>Not yet.</strong>" }), element("pre", { class: "output", text: result.output }));
      }
      drawHelp();
    } catch (failure) {
      status.replaceChildren(element("p", { class: "bad", text: "The check could not run: " + failure.message }));
    } finally {
      check.disabled = false;
    }
  }, true);
  onCommandEnter(area, () => check.click());

  const startOver = button("Start over", async () => {
    if (!confirm("Replace your code with the original starting point?")) return;
    base = (await api("POST", `lessons/${lesson.slug}/reset`)).code;
    area.value = base;
    status.replaceChildren();
  });

  main.append(area,
    element("p", { class: "soft" }, "⌘/Ctrl+Enter checks your code.",
      folder && " You can also edit ",
      folder && element("code", { text: `${folder}/${lesson.slug}/exercise.go` }),
      folder && " in your own editor."),
    element("div", { class: "row" }, check, startOver), status, help);
  drawHelp();
}

// ---- start ----

(async () => {
  try {
    const [course, saved] = await Promise.all([api("GET", "course"), api("GET", "progress")]);
    ({ lessons, folder } = course);
    progress = { lessons: saved.lessons || {}, review: saved.review || {} };
    window.addEventListener("hashchange", route);
    await route();
  } catch (failure) {
    main.replaceChildren(element("p", { class: "bad", text: "The tutorial could not start: " + failure.message }));
  }
})();
