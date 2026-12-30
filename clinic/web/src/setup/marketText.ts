import { languages } from '../text'

// Only administrators need these words, so they come with the screen that changes a setup.
const en = {
  'market.title': 'From the marketplace or a file',
  'market.hint': 'This changes only the draft on this screen. Look at it, then switch it on.',
  'market.none': 'The marketplace has nothing for this part yet.',
  'market.name': 'Name',
  'market.by': 'By',
  'market.price': 'Price',
  'market.free': 'Free',
  'market.use': 'Use',
  'market.useThis': 'Use {name}',
  'market.code': 'Code of your purchase',
  'market.codeHint': 'You find it in the marketplace, under “My purchases”.',
  'market.buy': 'Buy it in the marketplace',
  'market.done': '“{name}” is on this screen now. Nothing changed for the clinic yet.',
  'market.open': 'Open a file',
  'market.save': 'Save as a file',
  'market.otherFile': 'This file is for another part of the setup.',
  'market.noFile': 'This is not a file with a setup.',
  'market.own.theme': 'Your clinic’s name and logo stay, and are never in the file.',
  'market.own.dashboard': 'Your notice for everybody stays, and is never in the file.',
  'problem.market_unreachable': 'The marketplace can’t be reached right now. Everything else works.',
  'problem.market_unusable': 'This app can’t use it. Nothing was changed.',
  'problem.code_needed': 'This code doesn’t fit. Check it under “My purchases” in the marketplace.',
}

const ar: typeof en = {
  'market.title': 'من المتجر أو من ملف',
  'market.hint': 'هذا يغيّر المسودة على هذه الشاشة فقط. اطّلع عليها ثم فعّلها.',
  'market.none': 'لا يوجد في المتجر شيء لهذا الجزء بعد.',
  'market.name': 'الاسم',
  'market.by': 'من',
  'market.price': 'السعر',
  'market.free': 'مجاني',
  'market.use': 'استخدام',
  'market.useThis': 'استخدام {name}',
  'market.code': 'رمز الشراء',
  'market.codeHint': 'تجده في المتجر ضمن «My purchases».',
  'market.buy': 'الشراء من المتجر',
  'market.done': '«{name}» معروض الآن على هذه الشاشة. لم يتغير شيء في العيادة بعد.',
  'market.open': 'فتح ملف',
  'market.save': 'حفظ كملف',
  'market.otherFile': 'هذا الملف لجزء آخر من الإعداد.',
  'market.noFile': 'هذا ليس ملف إعداد.',
  'market.own.theme': 'يبقى اسم عيادتكم وشعارها، ولا يكونان في الملف أبدًا.',
  'market.own.dashboard': 'يبقى إعلانكم للجميع، ولا يكون في الملف أبدًا.',
  'problem.market_unreachable': 'لا يمكن الوصول إلى المتجر الآن. كل شيء آخر يعمل.',
  'problem.market_unusable': 'لا يستطيع هذا التطبيق استخدامه. لم يتغير شيء.',
  'problem.code_needed': 'هذا الرمز غير مناسب. تحقق منه في المتجر ضمن «My purchases».',
}

Object.assign(languages.en!.messages, en)
Object.assign(languages.ar!.messages, ar)
