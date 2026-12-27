import util from '../../util/index.js';
import getSiblings from '../siblings.js';
const {dom, isStr} = util;


const win = global.window;
const maxFiles = 20;
const maxSize = 2097152;
const reName = /\.(srt|vtt)$/i;
const reExtension = /\.[^.]*$/;
const reVideo = /^vid(-|$)/;

// Old files do not say how they are encoded: the language in their name is the
// best guess, then the one of the page.
const encodings = {
    zh: ['gb18030', 'big5'],
    'zh-tw': ['big5', 'gb18030'],
    'zh-hk': ['big5', 'gb18030'],
    'zh-hant': ['big5', 'gb18030'],
    ja: ['shift_jis', 'euc-jp'],
    ko: ['euc-kr'],
    bg: ['windows-1251'],
    ru: ['windows-1251'],
    sr: ['windows-1250'],
    uk: ['windows-1251'],
    cs: ['windows-1250'],
    hr: ['windows-1250'],
    hu: ['windows-1250'],
    pl: ['windows-1250'],
    ro: ['windows-1250'],
    sk: ['windows-1250'],
    sl: ['windows-1250'],
    el: ['windows-1253'],
    tr: ['windows-1254'],
    he: ['windows-1255']
};
// common in names, but other or no language codes
const otherNames = {
    chs: 'zh-Hans', sc: 'zh-Hans', gb: 'zh-Hans', 简体: 'zh-Hans', 简中: 'zh-Hans',
    cht: 'zh-Hant', tc: 'zh-Hant', big5: 'zh-Hant', 繁體: 'zh-Hant', 繁中: 'zh-Hant',
    jp: 'ja', kr: 'ko', cz: 'cs', gr: 'el', dk: 'da', se: 'sv',
    sdh: '' // for the deaf and hard of hearing
};

const stemOf = label => label.replace(reExtension, '').normalize();
const byLanguage = (map, language) => {
    const code = language.toLowerCase();
    return map[code] || map[code.replace(/-[a-z\d]+$/, '')] || map[code.split('-')[0]];
};

// The language that a part of a name stands for, like "en", "zh-TW", or "eng".
const findLanguage = part => {
    const other = otherNames[part.toLowerCase()];
    const code = isStr(other) ? other : part.replace(/_/g, '-');
    if (!(/^[a-z]{2,3}(-[a-z\d]{2,8})*$/i).test(code)) {
        return '';
    }
    try {
        const language = new win.Intl.Locale(code).toString();
        const name = new win.Intl.DisplayNames(['en'], {type: 'language', fallback: 'none'}).of(language);
        return name ? language : '';
    } catch {
        return ''; // not a language, or an old browser
    }
};

// "German", or "Chinese / English" for a file with both
const nameLanguages = (languages, pageLanguage) => {
    try {
        const names = new win.Intl.DisplayNames([pageLanguage], {type: 'language'});
        return languages.map(language => names.of(language)).join(' / ');
    } catch {
        return languages.join(' / ');
    }
};

// The subtitles of a video: "film.srt" and "film.en.vtt" belong to "film.mp4", but
// "film.part2.srt" does not if there is a "film.part2.mp4".
const findFiles = (item, siblings) => {
    const stem = stemOf(item.label);
    const videos = siblings.filter(other => reVideo.test(other.type)).map(other => stemOf(other.label));
    const isOfOther = name => videos.some(other => other.length > stem.length && (name + '.').startsWith(other + '.'));
    return siblings
        .filter(({label}) => reName.test(label))
        .map(file => ({file, name: stemOf(file.label)}))
        .filter(({name}) => (name + '.').startsWith(stem + '.') && !isOfOther(name))
        .map(({file, name}) => {
            const rest = name.slice(stem.length + 1);
            const languages = rest.split(/[.&+,\s]+/).map(findLanguage).filter(Boolean);
            return {file, rest, languages, language: languages[0] || ''};
        })
        .sort((a, b) => a.file.label < b.file.label ? -1 : 1)
        .slice(0, maxFiles);
};

const decode = (buffer, language, pageLanguage) => {
    const bytes = new Uint8Array(buffer);
    const [first, second] = bytes;
    const guesses = ['utf-8', ...byLanguage(encodings, language || pageLanguage) || []];
    if (first === 0xff && second === 0xfe) {
        guesses.unshift('utf-16le');
    } else if (first === 0xfe && second === 0xff) {
        guesses.unshift('utf-16be');
    }
    for (const encoding of guesses) {
        try {
            return new win.TextDecoder(encoding, {fatal: true}).decode(bytes);
        } catch {/* the next one */}
    }
    return new win.TextDecoder('windows-1252').decode(bytes);
};

const reTime = /^\s*(?:(\d{1,3}):)?(\d{1,2}):(\d{1,2})[,.](\d{1,3})\s*-->\s*(?:(\d{1,3}):)?(\d{1,2}):(\d{1,2})[,.](\d{1,3})/;
const formatTime = ([hours = '0', minutes, seconds, fraction]) => {
    return [hours, minutes, seconds].map(part => part.padStart(2, '0')).join(':') + '.' + fraction.padEnd(3, '0');
};

// Of the tags only bold, italic and underlined text is known in WebVTT. "{\an8}"
// puts a text at the top, the other codes in braces are left out.
const reTop = /\{\\an[789]\}/;
const convertText = text => text
    .replace(/\{\\[^{}]*\}/g, '')
    .replace(/<(?!\/?[biu]>)\/?[a-z][^<>]*>/gi, '')
    .replace(/&(?!(?:amp|lt|gt|nbsp|lrm|rlm|#\d+);)/g, '&amp;')
    .replace(/<(?!\/?[biu]>)/gi, '&lt;')
    .replace(/<(\/?)([biu])>/gi, (tag, slash, name) => `<${slash}${name.toLowerCase()}>`)
    .replace(/-->/g, '--&gt;');

// Browsers only know WebVTT. In there an empty line ends a text, some SRT files
// have them in the middle. The line above a time is a number, it is not shown.
const toVtt = srt => {
    const cues = [];
    let text = null;
    srt.split(/\r\n|\r|\n/).filter(line => line.trim()).forEach(line => {
        const time = reTime.exec(line);
        if (time) {
            if (text && (/^\s*\d+\s*$/).test(text[text.length - 1])) {
                text.pop();
            }
            text = [];
            cues.push({time: `${formatTime(time.slice(1, 5))} --> ${formatTime(time.slice(5, 9))}`, text});
        } else if (text) {
            text.push(line);
        }
    });
    const parts = cues.filter(cue => cue.text.length).map(cue => {
        const content = cue.text.join('\n');
        return `${cue.time}${reTop.test(content) ? ' line:0' : ''}\n${convertText(content)}`;
    });
    return ['WEBVTT', ...parts].join('\n\n') + '\n';
};

const loadFile = async ({file, language}, pageLanguage) => {
    if (file.size > maxSize) {
        return null;
    }
    const response = await win.fetch(file.absHref);
    if (!response.ok) {
        return null;
    }
    const text = decode(await response.arrayBuffer(), language, pageLanguage);
    return text.startsWith('WEBVTT') ? text : toVtt(text);
};

// The one that is shown at first: in the language of the page, or the one
// without a language.
const findDefault = (files, pageLanguage) => {
    const code = pageLanguage.toLowerCase();
    const isScript = language => (/^zh-(hant|tw|hk|mo)/i).test(language);
    const matches = [
        ({language}) => language.toLowerCase() === code,
        ({language}) => language.split('-')[0] === code.split('-')[0] && isScript(language) === isScript(code),
        ({rest}) => !rest,
        ({language}) => language.split('-')[0] === code.split('-')[0],
        () => true
    ];
    return matches.map(fn => files.find(fn)).find(Boolean);
};

// Browsers choose a track by themselves, too, in the language of the system: it
// would be shown together with ours. They do that after the tracks were added, or
// when the video is known. Later changes are those of the visitor.
const show = (video, track) => {
    const {textTracks} = video;
    const update = () => [...textTracks].forEach(other => {
        const mode = other === track ? 'showing' : 'disabled';
        if (other.mode !== mode) {
            other.mode = mode;
        }
    });
    const stop = () => win.setTimeout(() => textTracks.removeEventListener('change', update), 1000);
    textTracks.addEventListener('change', update);
    if (video.readyState > 0) {
        stop();
    } else {
        video.addEventListener('loadedmetadata', stop, {once: true});
    }
    update();
};

let urls = []; // of the last video

// Adds the subtitles in the folder of a video to its player, which shows them in
// its menu. They can come later than the video.
const add = async (item, video, isWanted) => {
    const pageLanguage = win.document.documentElement.lang || 'en';
    const files = findFiles(item, await getSiblings(item));
    const texts = await Promise.all(files.map(file => loadFile(file, pageLanguage).catch(() => null)));
    const loaded = files.map((file, idx) => ({...file, text: texts[idx]})).filter(({text}) => text);
    if (!loaded.length || !isWanted()) {
        return;
    }

    const shown = findDefault(loaded, pageLanguage);
    urls.forEach(url => win.URL.revokeObjectURL(url));
    urls = loaded.map(({text}) => win.URL.createObjectURL(new win.Blob([text], {type: 'text/vtt'})));
    const names = loaded.map(({file, rest, languages}) => languages.length ? nameLanguages(languages, pageLanguage) : rest || file.label);
    const $tracks = loaded.map((entry, idx) => {
        const isUnique = names.indexOf(names[idx]) === names.lastIndexOf(names[idx]);
        return dom('<track kind="subtitles"/>')
            .attr('label', isUnique ? names[idx] : entry.file.label)
            .attr('srclang', entry.language || pageLanguage)
            .attr('src', urls[idx])
            .appTo(video);
    });
    show(video, $tracks[loaded.indexOf(shown)][0].track);
};


export default {add, findFiles, findDefault, decode, toVtt};
