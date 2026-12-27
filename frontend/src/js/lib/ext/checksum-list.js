import util from '../util/index.js';
import server from '../server.js';
import Item from '../model/item.js';
import loadText from './preview/load-text.js';
const {values, map} = util;


// Files with checksums next to a file: one for it alone, or lists of the whole
// folder like those of Debian (SHA256SUMS), Fedora (...-CHECKSUM) and GoReleaser
// (..._checksums.txt).
const ownSuffixes = ['.sha256', '.sha256sum', '.sha256.txt', '.checksum'];
const reList = /(^|[-_.])(sha256sums?|checksums?)(\.txt|\.asc)?$/i;
const maxLists = 3;
const maxSize = 1048576;

// "sum  name" or "sum *name" of sha256sum, or only the sum
const reLine = /^([0-9a-f]{64})(?:(?: [ *]|\s+)(.+))?$/i;
// "SHA256 (name) = sum" of BSD and "SHA2-256(name)= sum" of OpenSSL
const reTagged = /^SHA(?:2-)?256 ?\((.+)\) ?= ?([0-9a-f]{64})$/i;

const parse = text => text.split(/\r?\n/).flatMap(line => {
    line = line.trimEnd();
    const [, taggedName, taggedSum] = reTagged.exec(line) || [];
    const [, sum = taggedSum, name = taggedName] = reLine.exec(line) || [];
    return sum ? [{sum: sum.toLowerCase(), name}] : [];
});

// Whether a text has the sum for the file: true, false, or null if it does not
// say anything about it. The names of a list are those in its folder. A file for
// one other file alone can have the folder where it was made, or no name.
const compare = (text, {name, sum, isOwn}) => {
    const same = other => other.normalize() === name.normalize();
    const found = parse(text).filter(entry => {
        if (!entry.name) {
            return isOwn;
        }
        return same(entry.name.replace(/^\.\//, '')) || isOwn && same(entry.name.replace(/^.*[\\/]/, ''));
    });
    return found.length ? found.some(entry => entry.sum === sum) : null;
};

const findLists = (item, siblings) => {
    const files = siblings.filter(other => other !== item && !other.isFolder());
    const names = new Set(files.map(other => other.label.toLowerCase()).concat(item.label.toLowerCase()));
    const ownNames = ownSuffixes.map(suffix => item.label.toLowerCase() + suffix);
    // not those for another file alone
    const isOfOther = name => ownSuffixes.some(suffix => name.endsWith(suffix) && names.has(name.slice(0, -suffix.length)));
    const own = files.filter(other => ownNames.includes(other.label.toLowerCase()));
    const lists = files.filter(other => reList.test(other.label) && !own.includes(other) && !isOfOther(other.label.toLowerCase()));
    return [
        ...own.map(list => ({list, isOwn: true})),
        ...lists.map(list => ({list, isOwn: false}))
    ].slice(0, maxLists);
};

// The files next to an item. Only a part of them is known in search results.
const getSiblings = async ({parent}) => {
    if (!parent) {
        return [];
    }
    if (parent.isCurrentFolder()) {
        return values(parent.content);
    }
    const json = await server.request({action: 'get', items: {href: parent.absHref, what: 1}});
    return map(json && json.items, data => Item.get(data)).filter(other => other && other.parent === parent);
};

// Loads what is written about an item. Resolves to a function that compares its
// sum with that: {list, isSame} for the first list that has the file, or null.
const load = async item => {
    const lists = findLists(item, await getSiblings(item));
    const texts = await Promise.all(lists.map(({list}) => loadText(list, maxSize).catch(() => ({isFailed: true}))));
    return sum => {
        for (const [idx, {list, isOwn}] of lists.entries()) {
            const {content, isFailed} = texts[idx];
            const isSame = isFailed ? null : compare(content, {name: item.label, sum, isOwn});
            if (isSame !== null) {
                return {list, isSame};
            }
        }
        return null;
    };
};


export default {load};
