// The most used characters, in both Traditional and Simplified forms, with
// Chinese punctuation. Text read in the wrong legacy encoding turns into
// rare characters and kana, so the reading with more of these is the right one.
const common = new Set(
  '的一是不了在人有我他這这個个們们中來来上大為为和國国地到以說说時时要就出會会可也你對对生能而子那得於于著着下自之年過过' +
    '發发後后作裡里用道行所然家種种事成方多經经麼么去法學学如都同現现當当沒没動动面起看定天分還还進进好小部其些主樣样理心' +
    '她本前開开但因只從从想實实日者意無无力它與与長长把機机十民第公此已工使情明性知全三又關关點点正外將将兩两高間间由問问' +
    '很最重並并物手應应向頭头文體体美相見见被利什二等或新己身果加月話话合回代內内信表化老給给位次度門门任常先海通教兒儿原' +
    '聲声提立及比解水名真處处走各入幾几口認认條条平氣气題题活更別别打女變变四神總总何電电數数安少才結结反受目太量再感做' +
    '接必場场件管直指克許许至形便空決决展馬马五眼書书非則则聽听白卻却光放強强即像難难且思王完設设色路記记品住告類类求程' +
    '邊边死張张該该交萬万取拉望覺觉領领共確确傳传師师觀观清今切讓让識识候帶带笑飛飞風风步改收根造言每車车親亲快辦办往元' +
    '始怎呢存未遠远叫台單单影具字愛爱流連连深算百需價价花城石離离請请似線线火斷断滿满支視视越容照須须九寫写稱称包片乎早' +
    '除找吧阿圖图念六引首另周較较語语落青隨随選选紅红響响雖虽半節节土某黑七興兴孩站留講讲終终答緊紧黃黄絕绝奇母依群故按' +
    '河江害雙双客舉举殺杀父密低朝友止細细願愿千男錢钱破熱热助倒坐船臉脸刻樂乐否剛刚久錯错晚試试，。、「」『』！？：；…',
);

function score(text: string): number {
  let hits = 0;
  for (const ch of text) if (common.has(ch)) hits++;
  return hits;
}

/** Hiragana and full-width katakana, which only Japanese read right has many of. */
function kanaCount(text: string): number {
  let n = 0;
  for (const ch of text) if (ch >= '\u3041' && ch <= '\u30ff') n++;
  return n;
}

/** An encoding a text file is read in, by the name both browsers and hako know it by. */
export type Charset = 'utf-8' | 'utf-16le' | 'utf-16be' | 'big5' | 'gbk' | 'shift_jis';

/** Decodes bytes that may stop partway through a character, which is held back, not shown broken. */
function decode(bytes: Uint8Array, charset: Charset): string {
  return new TextDecoder(charset).decode(bytes, { stream: true });
}

/**
 * UTF-16 without a byte order mark, by its zero bytes, which no other text
 * has: the high half of every ASCII character, on one side of each pair.
 */
function utf16(bytes: Uint8Array): Charset | undefined {
  let even = 0;
  let odd = 0;
  for (let i = 0; i < bytes.length; i++) {
    if (bytes[i] !== 0) continue;
    if (i % 2 === 0) even++;
    else odd++;
  }
  if (even + odd < 4) return undefined;
  if (odd >= (even + odd) * 0.9) return 'utf-16le';
  if (even >= (even + odd) * 0.9) return 'utf-16be';
  return undefined;
}

/**
 * Reads a text file's bytes, which may stop partway through a character:
 * UTF-16 by its byte order mark or its zero bytes, UTF-8 when it fits but
 * for the odd broken byte, otherwise Big5, GBK or Shift_JIS, whichever
 * reads as more ordinary Chinese or Japanese.
 */
export function decodeText(bytes: Uint8Array): { text: string; charset: Charset } {
  const read = (charset: Charset) => ({ text: decode(bytes, charset), charset });
  if (bytes[0] === 0xff && bytes[1] === 0xfe) return read('utf-16le');
  if (bytes[0] === 0xfe && bytes[1] === 0xff) return read('utf-16be');
  const wide = utf16(bytes);
  if (wide) return read(wide);
  const utf8 = read('utf-8');
  // Big5 or GBK read as UTF-8 breaks at nearly every character past ASCII,
  // however much English is around it.
  let broken = 0;
  let past = 0;
  for (const ch of utf8.text) {
    if (ch === '\uFFFD') broken++;
    if (ch > '\u007f') past++;
  }
  if (broken * 100 <= past) return utf8;
  const scored = (['big5', 'gbk', 'shift_jis'] as const).map((charset) => {
    const r = read(charset);
    return { ...r, score: score(r.text) + kanaCount(r.text) };
  });
  const best = scored.reduce((best, r) => (r.score > best.score ? r : best));
  return { text: best.text, charset: best.charset };
}

// Common characters written one way in Simplified and another in Traditional.
const simplifiedOnly = new Set(
  '这个们来为国说时会对发过么学经现当没动还进从实无与长机关点将两间问头应体见内话给门儿声处认几条气题别变总电数结决马' +
    '书则听却强难设记类边张该万觉领确传师观让识带飞风车亲办远单爱连价离请线断满视须写称较语随选红响虽节兴讲终紧黄绝双举',
);
const traditionalOnly = new Set(
  '這個們來為國說時會對發過麼學經現當沒動還進從實無與長機關點將兩間問頭應體見內話給門兒聲處認幾條氣題別變總電數結決馬' +
    '書則聽卻強難設記類邊張該萬覺領確傳師觀讓識帶飛風車親辦遠單愛連價離請線斷滿視須寫稱較語隨選紅響雖節興講終緊黃絕雙舉',
);

const kana = /[\p{Script=Hiragana}\p{Script=Katakana}]/u;

/**
 * Whether text is Chinese written in Simplified characters. Japanese, which
 * also writes 会 and 学, is told by its kana.
 */
export function isSimplified(text: string): boolean {
  let simplified = 0;
  let traditional = 0;
  let japanese = 0;
  for (const ch of text) {
    if (simplifiedOnly.has(ch)) simplified++;
    else if (traditionalOnly.has(ch)) traditional++;
    else if (kana.test(ch)) japanese++;
  }
  return simplified >= 3 && simplified > traditional && simplified > japanese;
}
