import scar from 'scar';
import util from '../../../../src/js/lib/util/index.js';

const {test, assert} = scar;
const {sanitizeHtml} = util;

test('util.sanitizeHtml()', () => {
    assert.equal(typeof sanitizeHtml, 'function', 'is function');

    const unsafeUrl = ['java', 'script:alert(3)'].join('');
    const dirty = [
        '<img src="image.jpg" onerror="alert(1)">',
        '<script>alert(2)</script>',
        `<a href="${unsafeUrl}">unsafe</a>`,
        '<strong>safe</strong>'
    ].join('');
    const clean = sanitizeHtml(dirty);

    assert.ok(!clean.includes('onerror'), 'removes event handlers');
    assert.ok(!clean.includes('<script'), 'removes script elements');
    assert.ok(!clean.includes(unsafeUrl), 'removes unsafe URLs');
    assert.ok(clean.includes('<strong>safe</strong>'), 'preserves safe markup');
});

test('util.sanitizeHtml() drops style elements, ids and names', () => {
    const dirty = [
        '<p>text</p><style>#view{display:none}</style><p>more</p>',
        '<div id="items" name="pass" class="keep">cover</div>',
        '<svg><style>*{display:none}</style><rect id="x" width="1" height="1"></rect></svg>',
        '<form name="cookie"><input name="getElementById"></form>',
        '<a href="https://example.com/" target="_blank">link</a>'
    ].join('');

    const clean = sanitizeHtml(dirty);
    assert.ok(!clean.includes('<style'), 'removes style elements, also in svg');
    assert.ok(!(/\sid=/).test(clean), 'removes id attributes');
    assert.ok(!(/\sname=/).test(clean), 'removes name attributes');
    assert.ok(clean.includes('class="keep"'), 'keeps the class');
    assert.ok(clean.includes('href="https://example.com/"'), 'keeps links');
    assert.ok(!clean.includes('target='), 'removes the target');
    assert.ok(clean.includes('<p>text</p>') && clean.includes('<p>more</p>'), 'keeps the text around a style element');
});

test('util.sanitizeHtml() drops style attributes', () => {
    const clean = sanitizeHtml('<div style="position:fixed;inset:0;background:red">cover</div><b style="color:red">x</b>');
    assert.ok(!clean.includes('style'), 'removes inline styles');
    assert.ok(clean.includes('cover') && clean.includes('<b>x</b>'), 'keeps the content');
});

test('util.sanitizeHtml() drops forms', () => {
    const task = '<ul><li><input checked="" disabled="" type="checkbox"> done</li></ul>';
    const dirty = [
        '<form action="https://example.com/login"><label>Password <input type="password"></label>',
        '<input><input type="submit" value="Send"><input type="image" src="https://example.com/x.png">',
        '<input type="checkbox"><button>Log in</button><textarea>area</textarea>',
        '<select><option>one</option></select></form><dialog open>window</dialog>',
        task
    ].join('');
    const count = html => {
        const el = global.window.document.createElement('div');
        el.innerHTML = html;
        return el.querySelectorAll('form, input, button, textarea, select, option, dialog').length;
    };

    const clean = sanitizeHtml(dirty);
    assert.equal(count(clean), 1, 'keeps only the checkbox of the task list');
    assert.ok(clean.includes('type="checkbox"') && clean.includes('disabled') && clean.includes('done'), 'that one is there');
    assert.ok(!clean.includes('example.com'), 'no address of the form is left');
    assert.ok(clean.includes('Password') && clean.includes('Log in'), 'the text stays');
});
