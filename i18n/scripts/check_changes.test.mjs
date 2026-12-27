// Copyright (c) 2015-present Mattermost, Inc. All Rights Reserved.
// See LICENSE.txt for license information.

// Each test changes a branch, and checks what check_changes.mjs says about it:
// a finished translation run, a hand edit on a translations/* branch, and a
// branch outside a translation run, such as master.
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {after, before, describe, test} from 'node:test';

import {finishRun, json, makeRepo, seed, serverSource, webappSource} from './lib/fixture.mjs';

describe('check_changes.mjs', () => {
    let repo;
    let base;
    let workdir;
    const check = () => repo.run('check_changes.mjs', '--base', base);
    const tamper = (rel, fn) => {
        const original = repo.read(rel);
        repo.write(rel, fn(original));
        try {
            return check();
        } finally {
            repo.write(rel, original);
        }
    };
    const editJSON = (rel, fn) => tamper(rel, (text) => {
        const body = JSON.parse(text);
        fn(body);
        return json(body);
    });

    before(() => {
        repo = makeRepo();
        base = seed(repo).C;
        workdir = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-run-'));
        finishRun(repo, base, workdir);
    });
    after(() => {
        fs.rmSync(repo.root, {recursive: true, force: true});
        fs.rmSync(workdir, {recursive: true, force: true});
    });

    describe('a translation run', () => {
        test('passes as finalize wrote it', () => {
            const r = check();
            assert.equal(r.status, 0, r.stdout + r.stderr);
            assert.match(r.stdout, /checked as a translation run/);
        });

        test('rejects a change to the English', () => {
            const r = editJSON('webapp/channels/src/i18n/en.json', (b) => {
                b['app.title'].defaultMessage = 'Channel options';
            });
            assert.equal(r.status, 1);
            assert.match(r.stderr, /app\.title: the English changed/);
        });

        test('accepts a description that was empty, and rejects rewriting one that was not', () => {
            const ok = editJSON('webapp/channels/src/i18n/en.json', (b) => {
                b['app.plain'].description = 'Button that closes the dialog';
            });
            assert.equal(ok.status, 0, ok.stderr);

            const r = editJSON('webapp/channels/src/i18n/en.json', (b) => {
                b['app.title'].description = 'Something else';
            });
            assert.equal(r.status, 1);
            assert.match(r.stderr, /only descriptions that were empty/);
        });

        test('rejects a translation outside the worklist', () => {
            const r = editJSON('webapp/channels/src/i18n/ru.json', (b) => {
                b['app.title'] = 'Параметры канала';
            });
            assert.equal(r.status, 1);
            assert.match(r.stderr, /app\.title changed, but it is not in this locale's worklist/);
        });

        test('holds a carried rename with a different translation to the rules for new work', () => {
            const r = editJSON('webapp/channels/src/i18n/de.json', (b) => {
                b['app.remove_member'] = 'Mitglied {name} entfernen';
            });
            assert.equal(r.status, 1);
            assert.match(r.stderr, /de\.json: app\.remove_member: /);
        });

        test('rejects removing a key en.json still has', () => {
            const r = editJSON('webapp/channels/src/i18n/de.json', (b) => {
                delete b['app.title'];
            });
            assert.equal(r.status, 1);
            assert.match(r.stderr, /app\.title removed, but en\.json still has it/);
        });

        test('rejects a deleted catalog', () => {
            const file = path.join(repo.root, 'server/i18n/de.json');
            const original = repo.read('server/i18n/de.json');
            fs.rmSync(file);
            try {
                const d = check();
                assert.equal(d.status, 1, d.stdout + d.stderr);
                assert.match(d.stderr, /server\/i18n\/de\.json: removed; removing a locale is a pull request of its own/);
            } finally {
                repo.write('server/i18n/de.json', original);
            }
        });

        test('rejects a baseline moved before every worklist key is translated', () => {
            const r = editJSON('i18n/baseline.json', (b) => {
                b.webapp.de = base;
            });
            assert.equal(r.status, 1);
            assert.match(r.stderr, /webapp\/de moved, but 2 worklist key\(s\) have no translation, such as app\.archive_channel, app\.new/);
        });

        test('rejects a baseline moved anywhere but the base', () => {
            const r = editJSON('i18n/baseline.json', (b) => {
                b.webapp.ru = repo.git('rev-parse', 'HEAD~2');
            });
            assert.equal(r.status, 1);
            assert.match(r.stderr, /but a run moves it to its base/);
        });

        test('rejects a changed glossary entry, and files a run has no business in', () => {
            const r = editJSON('i18n/glossary/ru.json', (b) => {
                b.Mattermost.note = 'changed';
            });
            assert.equal(r.status, 1);
            assert.match(r.stderr, /"Mattermost" changed; a run only adds terms/);

            const s = tamper('i18n/style.json', (text) => text.replace('"formal"', '"informal"'));
            assert.equal(s.status, 1);
            assert.match(s.stderr, /i18n\/style\.json: a run changes only/);
        });

        test('is judged by the glossary it started from', () => {
            const en = repo.read('i18n/glossary/en.json');
            const ru = repo.read('i18n/glossary/ru.json');
            const de = repo.read('i18n/glossary/de.json');
            const catalog = repo.read('webapp/channels/src/i18n/ru.json');
            const add = (text, entry) => json({...JSON.parse(text), 'Save changes': entry});
            repo.write('i18n/glossary/en.json', add(en, {definition: 'x', partOfSpeech: 'noun', doNotTranslate: true}));
            repo.write('i18n/glossary/ru.json', add(ru, {target: 'Save changes'}));
            repo.write('i18n/glossary/de.json', add(de, {target: 'Save changes'}));
            repo.write('webapp/channels/src/i18n/ru.json', json({...JSON.parse(catalog), 'app.new': 'Save changes'}));
            try {
                const r = check();
                assert.equal(r.status, 0, r.stderr);
                assert.match(r.stdout, /warning: .*ru\.json: app\.new: identical to the English/);
            } finally {
                repo.write('i18n/glossary/en.json', en);
                repo.write('i18n/glossary/ru.json', ru);
                repo.write('i18n/glossary/de.json', de);
                repo.write('webapp/channels/src/i18n/ru.json', catalog);
            }
        });

        test('rejects a new glossary term whose target the catalogs never use', () => {
            const files = ['en', 'ru', 'de'].map((l) => `i18n/glossary/${l}.json`);
            const originals = files.map((f) => repo.read(f));
            const entries = [
                {definition: 'The modal for one channel.', partOfSpeech: 'noun', doNotTranslate: false},
                {target: 'параметры канала'},
                {target: 'Kanaleinstellungen'},
            ];
            files.forEach((f, i) => repo.write(f, json({...JSON.parse(originals[i]), 'channel settings': entries[i]})));
            try {
                const r = check();
                assert.equal(r.status, 1, r.stdout + r.stderr);
                assert.match(r.stderr, /error: i18n\/glossary\/ru\.json: "channel settings": the target "параметры канала" is in none/);
                assert.doesNotMatch(r.stderr, /de\.json: "channel settings"/);
            } finally {
                files.forEach((f, i) => repo.write(f, originals[i]));
            }
        });
    });

    describe('a hand edit on a translations/* branch', () => {
        before(() => repo.git('checkout', '-q', '-b', 'translations/fix', 'master'));
        after(() => repo.git('checkout', '-q', 'translations/test'));

        test('passes a correct fix without warnings, and does not treat it as a run', () => {
            const r = editJSON('webapp/channels/src/i18n/ru.json', (b) => {
                b['app.title'] = 'Параметры канала';
            });
            assert.equal(r.status, 0, r.stdout + r.stderr);
            assert.doesNotMatch(r.stdout, /^warning:|translation run/m);
            assert.match(r.stdout, /1 catalog entries changed .*: 0 error\(s\), 0 warning\(s\)/);
        });

        test('fails a fix that breaks a rule, and warns about a likely mistake', () => {
            const r = editJSON('webapp/channels/src/i18n/ru.json', (b) => {
                b['app.title'] = 'Настройки {count, plural, one {канала} other {каналов}}';
            });
            assert.equal(r.status, 1);
            assert.match(r.stderr, /ru\.json: app\.title: .*count/);

            const w = editJSON('webapp/channels/src/i18n/ru.json', (b) => {
                b['app.title'] = 'Channel settings';
            });
            assert.equal(w.status, 0);
            assert.match(w.stdout, /warning: .*app\.title: identical to the English/);
        });

        test('warns about a path through the UI that does not use the label it names', () => {
            const rel = 'webapp/channels/src/i18n/en.json';
            const original = repo.read(rel);
            const en = JSON.parse(original);
            en['app.hello'].defaultMessage = 'Read it in Channel settings > Mail.';
            repo.write(rel, json(en));
            try {
                const wrong = editJSON('webapp/channels/src/i18n/ru.json', (b) => {
                    b['app.hello'] = 'Прочитайте в Параметрах канала > Почта.';
                });
                assert.equal(wrong.status, 0, wrong.stderr);
                assert.match(wrong.stdout, /warning: .*ru\.json: app\.hello: the path step "Channel settings" uses none of this locale's labels for it: "Настройки канала" \(app\.title\)/);

                const right = editJSON('webapp/channels/src/i18n/ru.json', (b) => {
                    b['app.hello'] = 'Прочитайте в Настройках канала > Почта.';
                });
                assert.doesNotMatch(right.stdout, /path step/);
            } finally {
                repo.write(rel, original);
            }
        });
    });

    describe('outside a translation run', () => {
        before(() => repo.git('checkout', '-q', 'master'));
        after(() => repo.git('checkout', '-q', 'translations/test'));

        test('fails any change to a non-English catalog', () => {
            const r = editJSON('webapp/channels/src/i18n/ru.json', (b) => {
                b['app.title'] = 'Параметры канала';
            });
            assert.equal(r.status, 1, r.stdout + r.stderr);
            assert.match(r.stderr, /webapp\/channels\/src\/i18n\/ru\.json: changed outside a translation run/);
            assert.match(r.stdout, /outside a translation run, so only en\.json is checked/);
        });

        test('fails removing a key en.json dropped, in either surface', () => {
            const w = editJSON('webapp/channels/src/i18n/de.json', (b) => {
                delete b['app.gone'];
            });
            assert.equal(w.status, 1);
            assert.match(w.stderr, /de\.json: changed outside a translation run.*even to remove keys en\.json dropped/);

            const s = editJSON('server/i18n/de.json', (b) => b.pop());
            assert.equal(s.status, 1);
            assert.match(s.stderr, /server\/i18n\/de\.json: changed outside a translation run/);
        });

        test('fails renaming a catalog away', () => {
            repo.git('mv', 'server/i18n/de.json', 'server/i18n/de.json.bak');
            try {
                const r = check();
                assert.equal(r.status, 1, r.stdout + r.stderr);
                assert.match(r.stderr, /server\/i18n\/de\.json: changed outside a translation run/);
            } finally {
                repo.git('mv', 'server/i18n/de.json.bak', 'server/i18n/de.json');
            }
        });

        test('fails adding a catalog', () => {
            repo.write('server/i18n/fr.json', '[]\n');
            repo.git('add', 'server/i18n/fr.json');
            try {
                const r = check();
                assert.equal(r.status, 1, r.stdout + r.stderr);
                assert.match(r.stderr, /server\/i18n\/fr\.json: changed outside a translation run/);
            } finally {
                repo.git('rm', '-q', '-f', 'server/i18n/fr.json');
            }
        });

        test('fails a catalog change whose surface the branch drops from the config', () => {
            const config = repo.read('i18n/config.json');
            const body = JSON.parse(config);
            delete body.surfaces.server;
            repo.write('i18n/config.json', json(body));
            try {
                const r = editJSON('server/i18n/de.json', (b) => b.pop());
                assert.equal(r.status, 1, r.stdout + r.stderr);
                assert.match(r.stderr, /server\/i18n\/de\.json: changed outside a translation run/);
            } finally {
                repo.write('i18n/config.json', config);
            }
        });

        test('fails moving the baseline', () => {
            const r = editJSON('i18n/baseline.json', (b) => {
                b.webapp.de = base;
            });
            assert.equal(r.status, 1);
            assert.match(r.stderr, /i18n\/baseline\.json: changed outside a translation run/);
        });

        test('passes a change to en.json that leaves the translations behind', () => {
            const r = editJSON('webapp/channels/src/i18n/en.json', (b) => {
                b['app.count'].defaultMessage = '{total, number} {total, plural, one {channel} other {channels}}';
                delete b['app.title'];
                b['app.added'] = {defaultMessage: 'Export', description: 'Button that exports the channel to a file'};
            });
            assert.equal(r.status, 0, r.stdout + r.stderr);
        });

        test('fails a key added to en.json with no description', () => {
            const r = editJSON('webapp/channels/src/i18n/en.json', (b) => {
                b['app.added'] = {defaultMessage: 'Export', description: ''};
            });
            assert.equal(r.status, 1);
            assert.match(r.stderr, /en\.json: app\.added: added with no description/);

            const s = editJSON('server/i18n/en.json', (b) => {
                b.push({id: 'api.added', translation: 'Export failed', description: ' '});
            });
            assert.equal(s.status, 1);
            assert.match(s.stderr, /server\/i18n\/en\.json: api\.added: added with no description/);
        });

        test('fails a key whose English changed with no description, in either surface', () => {
            const r = editJSON('webapp/channels/src/i18n/en.json', (b) => {
                b['app.title'] = {defaultMessage: 'Channel options', description: ''};
            });
            assert.equal(r.status, 1, r.stdout + r.stderr);
            assert.match(r.stderr, /webapp\/channels\/src\/i18n\/en\.json: app\.title: English changed with no description/);

            const s = editJSON('server/i18n/en.json', (b) => {
                Object.assign(b.find((e) => e.id === 'api.items'), {translation: {one: '{{.Count}} entry', other: '{{.Count}} entries'}, description: ''});
            });
            assert.equal(s.status, 1, s.stdout + s.stderr);
            assert.match(s.stderr, /server\/i18n\/en\.json: api\.items: English changed with no description/);
        });

        test('fails a key whose English changed while its description was already empty', () => {
            const r = editJSON('webapp/channels/src/i18n/en.json', (b) => {
                b['app.plain'].defaultMessage = 'Got it';
            });
            assert.equal(r.status, 1, r.stdout + r.stderr);
            assert.match(r.stderr, /app\.plain: English changed with no description/);
        });

        test('passes a key whose English changed once its description is written, even as it was', () => {
            const rewritten = editJSON('webapp/channels/src/i18n/en.json', (b) => {
                b['app.title'] = {defaultMessage: 'Channel options', description: 'Title of the channel options modal'};
            });
            assert.equal(rewritten.status, 0, rewritten.stdout + rewritten.stderr);

            const reused = editJSON('server/i18n/en.json', (b) => {
                b.find((e) => e.id === 'api.items').translation = {one: '{{.Count}} entry', other: '{{.Count}} entries'};
            });
            assert.equal(reused.status, 0, reused.stdout + reused.stderr);
        });

        test('passes a key whose description was emptied but whose English did not change', () => {
            const r = editJSON('webapp/channels/src/i18n/en.json', (b) => {
                b['app.title'].description = '';
            });
            assert.equal(r.status, 0, r.stdout + r.stderr);
        });

        test('goes by I18N_TRANSLATION_RUN over the branch name', () => {
            const edit = (env) => {
                const rel = 'webapp/channels/src/i18n/ru.json';
                const original = repo.read(rel);
                repo.write(rel, json({...JSON.parse(original), 'app.title': 'Параметры канала'}));
                try {
                    return repo.runWith(env, 'check_changes.mjs', '--base', base);
                } finally {
                    repo.write(rel, original);
                }
            };
            const run = edit({I18N_TRANSLATION_RUN: 'true'});
            assert.equal(run.status, 0, run.stdout + run.stderr);

            repo.git('checkout', '-q', 'translations/fix');
            try {
                const r = edit({I18N_TRANSLATION_RUN: 'false'});
                assert.equal(r.status, 1);
                assert.match(r.stderr, /changed outside a translation run/);
            } finally {
                repo.git('checkout', '-q', 'master');
            }

            const bad = repo.runWith({I18N_TRANSLATION_RUN: 'yes'}, 'check_changes.mjs', '--base', base);
            assert.equal(bad.status, 2);
            assert.match(bad.stderr, /set it to true or false/);
        });
    });
});

// A key added in one cycle reaches the next baseline with no description,
// since descriptions are written at the start of a run. Renamed in the next
// cycle, it is a carry by the base's en.json and a changed item by the run's.
describe('check_changes.mjs on a run that describes a renamed key', () => {
    let repo;
    let workdir;

    before(() => {
        repo = makeRepo();
        repo.write('webapp/channels/src/i18n/en.json', webappSource({'app.old': ['Remove member', '']}));
        repo.write('webapp/channels/src/i18n/de.json', json({'app.old': 'Mitglied entfernen'}));
        repo.write('server/i18n/en.json', serverSource({}));
        const A = repo.commit('A');
        repo.write('i18n/baseline.json', json({server: {}, webapp: {de: A}}));
        repo.commit('B');
        repo.write('webapp/channels/src/i18n/en.json', webappSource({'app.remove_member': ['Remove member', '']}));
        repo.commit('C');
        workdir = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-run-'));
    });
    after(() => {
        fs.rmSync(repo.root, {recursive: true, force: true});
        fs.rmSync(workdir, {recursive: true, force: true});
    });

    test('passes the run as its own plan saw it', () => {
        const base = repo.git('rev-parse', 'HEAD');
        repo.git('checkout', '-q', '-b', 'translations/rename');
        const step = (script, ...args) => {
            const r = repo.run(script, ...args);
            assert.equal(r.status, 0, `${script}: ${r.stdout}${r.stderr}`);
        };
        fs.writeFileSync(path.join(workdir, 'descriptions.json'), JSON.stringify({webapp: {'app.remove_member': 'Button that removes a member from the channel'}}));
        step('fill_empty_descriptions.mjs', workdir);
        repo.commit('Describe');
        step('plan_translations.mjs', workdir, '--base', base);
        const de = JSON.parse(fs.readFileSync(path.join(workdir, 'worklists', 'de', '01.json'), 'utf8'));
        assert.equal(de.webapp['app.remove_member'].carriedFrom, 'app.old');

        const answers = path.join(workdir, 'translations', 'de', 'all.json');
        fs.mkdirSync(path.dirname(answers), {recursive: true});
        fs.writeFileSync(answers, JSON.stringify({webapp: {'app.remove_member': 'Mitglied aus dem Kanal entfernen'}}));
        step('finalize.mjs', workdir, '--no-verify');
        repo.commit('Translate');

        const r = repo.run('check_changes.mjs', '--base', base);
        assert.equal(r.status, 0, r.stdout + r.stderr);
        assert.match(r.stdout, /checked as a translation run/);
    });
});

describe('check_changes.mjs on a renamed locale', () => {
    let repo;
    let base;

    before(() => {
        repo = makeRepo();
        base = seed(repo).C;
    });
    after(() => {
        fs.rmSync(repo.root, {recursive: true, force: true});
    });

    const rename = (branch, edit = () => {}) => {
        repo.git('checkout', '-q', '-B', branch, base);
        for (const dir of ['webapp/channels/src/i18n', 'server/i18n', 'i18n/glossary']) {
            repo.git('mv', `${dir}/de.json`, `${dir}/de-DE.json`);
        }
        const baseline = JSON.parse(repo.read('i18n/baseline.json'));
        for (const entries of Object.values(baseline)) {
            entries['de-DE'] = entries.de;
            delete entries.de;
        }
        repo.write('i18n/baseline.json', json(baseline));
        edit();
        repo.commit('Rename de to de-DE');
        return repo.run('check_changes.mjs', '--base', base);
    };

    test('passes the catalogs and baseline moved to the new name, and checks it as no run', () => {
        const r = rename('translations/rename-de');
        assert.equal(r.status, 0, r.stdout + r.stderr);
        assert.doesNotMatch(r.stdout, /checked as a translation run/);
    });

    test('checks a rename that also changes a translation as a translation run', () => {
        const r = rename('translations/rename-de-edited', () => {
            const de = JSON.parse(repo.read('webapp/channels/src/i18n/de-DE.json'));
            de['app.title'] = 'Kanal-Einstellungen';
            repo.write('webapp/channels/src/i18n/de-DE.json', json(de));
        });
        assert.equal(r.status, 1, r.stdout + r.stderr);
        assert.match(r.stderr, /translation run: /);
    });

    test('rejects a rename outside a translations/* branch', () => {
        const r = rename('rename-de');
        assert.equal(r.status, 1, r.stdout + r.stderr);
        assert.match(r.stderr, /de-DE\.json: changed outside a translation run/);
    });
});

describe('check_changes.mjs on a run master has moved past', () => {
    let repo;
    let base;
    let workdir;

    before(() => {
        repo = makeRepo();
        base = seed(repo).C;
        workdir = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-run-'));
        finishRun(repo, base, workdir);
        repo.git('checkout', '-q', 'master');
        const en = JSON.parse(repo.read('webapp/channels/src/i18n/en.json'));
        en['app.later'] = {defaultMessage: 'Try later', description: 'Button that postpones the action'};
        repo.write('webapp/channels/src/i18n/en.json', json(en));
        repo.commit('D');
        repo.git('checkout', '-q', 'translations/test');
    });
    after(() => {
        fs.rmSync(repo.root, {recursive: true, force: true});
        fs.rmSync(workdir, {recursive: true, force: true});
    });

    test('fails a merge from master, and says how to refresh the run', () => {
        repo.git('-c', 'user.name=t', '-c', 'user.email=t@example.com', 'merge', '-q', '--no-edit', 'master');
        const r = repo.run('check_changes.mjs', '--upstream', 'master');
        assert.equal(r.status, 1);
        assert.match(r.stderr, /If its target branch has moved on since the run planned, run the translate-i18n skill again on the merged branch/);
    });

    test('passes the merge once a fresh run translates only what master added', () => {
        repo.git('-c', 'user.name=t', '-c', 'user.email=t@example.com', 'merge', '-q', '--no-edit', 'master');
        const delta = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-run-'));
        try {
            const plan = repo.run('plan_translations.mjs', delta, '--upstream', 'master');
            assert.equal(plan.status, 0, plan.stderr);

            const todo = JSON.parse(fs.readFileSync(path.join(delta, 'remaining', 'ru', '01.json'), 'utf8'));
            assert.deepEqual(Object.keys(todo.webapp), ['app.later']);
            assert.equal(todo.server, undefined);
            fs.mkdirSync(path.dirname(path.join(delta, todo.answers)), {recursive: true});
            fs.writeFileSync(path.join(delta, todo.answers), JSON.stringify({webapp: {'app.later': 'Попробовать позже'}}));
            const finalize = repo.run('finalize.mjs', delta, '--no-verify');
            assert.equal(finalize.status, 0, finalize.stdout + finalize.stderr);
            repo.commit('Translate the strings master added');

            const r = repo.run('check_changes.mjs', '--upstream', 'master');
            assert.equal(r.status, 0, r.stdout + r.stderr);
            assert.match(r.stdout, /checked as a translation run/);
        } finally {
            fs.rmSync(delta, {recursive: true, force: true});
        }
    });

    test('passes the run rebuilt from master, which translates only what master added', () => {
        repo.git('switch', '-q', '-C', 'translations/test', 'master');
        const next = repo.git('rev-parse', 'HEAD');
        const plan = repo.run('plan_translations.mjs', workdir, '--base', next);
        assert.equal(plan.status, 0, plan.stderr);
        assert.match(plan.stdout, /kept 6 answer\(s\) from the last plan, and dropped 0/);

        // For ru, which the run translated, only what master added is left,
        // in the slice the next translator takes.
        const todo = JSON.parse(fs.readFileSync(path.join(workdir, 'remaining', 'ru', '01.json'), 'utf8'));
        assert.deepEqual(Object.keys(todo.webapp), ['app.later']);
        fs.mkdirSync(path.dirname(path.join(workdir, todo.answers)), {recursive: true});
        fs.writeFileSync(path.join(workdir, todo.answers), JSON.stringify({webapp: {'app.later': 'Попробовать позже'}}));
        const finalize = repo.run('finalize.mjs', workdir, '--no-verify');
        assert.equal(finalize.status, 0, finalize.stdout + finalize.stderr);
        repo.commit('Translate');

        const r = repo.run('check_changes.mjs', '--upstream', 'master');
        assert.equal(r.status, 0, r.stdout + r.stderr);
        assert.match(r.stdout, /checked as a translation run/);
    });
});

// The run repairs ru's app.hello, then master renames it to app.greeting. After
// the merge, the delta run carries the repaired translation, which master's
// catalog, the base, has never held.
describe('check_changes.mjs on a refreshed run whose repair master renamed', () => {
    let repo;
    let workdir;
    let delta;

    before(() => {
        repo = makeRepo();
        const base = seed(repo).C;
        workdir = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-run-'));
        finishRun(repo, base, workdir);
        repo.git('checkout', '-q', 'master');
        const en = JSON.parse(repo.read('webapp/channels/src/i18n/en.json'));
        en['app.greeting'] = en['app.hello'];
        delete en['app.hello'];
        repo.write('webapp/channels/src/i18n/en.json', json(en));
        repo.commit('D');
        repo.git('checkout', '-q', 'translations/test');
        repo.git('-c', 'user.name=t', '-c', 'user.email=t@example.com', 'merge', '-q', '--no-edit', 'master');
        delta = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-run-'));
        for (const args of [['plan_translations.mjs', delta, '--upstream', 'master'], ['finalize.mjs', delta, '--no-verify']]) {
            const r = repo.run(...args);
            assert.equal(r.status, 0, `${args[0]}: ${r.stdout}${r.stderr}`);
        }
        repo.commit('Translate the strings master added');
    });
    after(() => {
        fs.rmSync(repo.root, {recursive: true, force: true});
        fs.rmSync(workdir, {recursive: true, force: true});
        fs.rmSync(delta, {recursive: true, force: true});
    });

    test('passes the repaired translation carried to the new key', () => {
        assert.equal(JSON.parse(repo.read('webapp/channels/src/i18n/ru.json'))['app.greeting'], 'У вас новая почта');
        const r = repo.run('check_changes.mjs', '--upstream', 'master');
        assert.equal(r.status, 0, r.stdout + r.stderr);
        assert.match(r.stdout, /checked as a translation run/);
    });

    test('holds a carried translation the base never held to the rules for new work', () => {
        const ru = JSON.parse(repo.read('webapp/channels/src/i18n/ru.json'));
        ru['app.greeting'] = 'У вас {count} новая почта';
        repo.write('webapp/channels/src/i18n/ru.json', json(ru));
        repo.commit('Change the carried translation');
        const r = repo.run('check_changes.mjs', '--upstream', 'master');
        assert.equal(r.status, 1, r.stdout + r.stderr);
        assert.match(r.stderr, /ru\.json: app\.greeting: /);
    });

    test('fails a carried rename left with no translation', () => {
        const ru = JSON.parse(repo.read('webapp/channels/src/i18n/ru.json'));
        ru['app.greeting'] = '';
        repo.write('webapp/channels/src/i18n/ru.json', json(ru));
        repo.commit('Empty the carried translation');
        const r = repo.run('check_changes.mjs', '--upstream', 'master');
        assert.equal(r.status, 1, r.stdout + r.stderr);
        assert.match(r.stderr, /app\.greeting is a rename of app\.hello, but has no translation/);
    });
});

// A rename carries the catalog's own translation as it is, so it is not held to
// the rules for new work, any more than the key under its old name was.
describe('check_changes.mjs on a run that carries a translation breaking a rule', () => {
    let repo;
    let workdir;

    before(() => {
        repo = makeRepo();
        const english = '{count, plural, one {# channel} other {# channels}}';
        repo.write('webapp/channels/src/i18n/en.json', webappSource({'app.old_count': [english, 'Number of channels']}));
        repo.write('webapp/channels/src/i18n/ru.json', json({'app.old_count': '{count, plural, one {# канал} other {# каналов}}'}));
        repo.write('server/i18n/en.json', serverSource({}));
        const A = repo.commit('A');
        repo.write('i18n/baseline.json', json({server: {}, webapp: {ru: A}}));
        repo.commit('B');
        repo.write('webapp/channels/src/i18n/en.json', webappSource({'app.channel_count': [english, 'Number of channels']}));
        repo.commit('C');
        workdir = fs.mkdtempSync(path.join(os.tmpdir(), 'i18n-run-'));
    });
    after(() => {
        fs.rmSync(repo.root, {recursive: true, force: true});
        fs.rmSync(workdir, {recursive: true, force: true});
    });

    test('passes the carried translation', () => {
        const base = repo.git('rev-parse', 'HEAD');
        repo.git('checkout', '-q', '-b', 'translations/master/carry');
        for (const args of [['plan_translations.mjs', workdir, '--base', base], ['finalize.mjs', workdir, '--no-verify']]) {
            const r = repo.run(...args);
            assert.equal(r.status, 0, `${args[0]}: ${r.stdout}${r.stderr}`);
        }
        assert.equal(JSON.parse(repo.read('webapp/channels/src/i18n/ru.json'))['app.channel_count'], '{count, plural, one {# канал} other {# каналов}}');
        repo.commit('Translate');

        const r = repo.run('check_changes.mjs', '--base', base);
        assert.equal(r.status, 0, r.stdout + r.stderr);
        assert.match(r.stdout, /checked as a translation run/);
    });
});
