package defuse

// lookalikes are, by the Latin letter each begins with, the letters that pass for
// it: those of other alphabets, small capitals, and what Unicode itself takes
// apart into the letter and marks. The alphabets that stand in order (full width,
// mathematical, in circles) are counted in fold. Capitals are asked as small ones.
var lookalikes = []string{
	"aаαɑ⍺ᴀꭺªàáâãäåāăąǎǟǡǻȁȃȧᴬᵃḁạảấầẩẫậắằẳẵặₐ𜳖",
	"bьвβʙƅᏼᴮᵇḃḅḇℬ𜳗",
	"cсϲⅽᴄⲥꮯƈçćĉċčᶜḉℂℭꟲ𜳘",
	"dԁժᴅꭰɗďᴰᵈḋḍḏḑḓⅅⅆⅾ𜳙",
	"eеєҽ℮ᴇɛꭼəèéêëēĕėęěȅȇȩᴱᵉḕḗḙḛḝẹẻẽếềểễệₑℯℰⅇ𜳚",
	"fϝғꜰƒքᶠḟℱꟳ𜳛",
	"gɡցɢɠᶃĝğġģǧǵᴳᵍḡℊ𜳜",
	"hһհʜнꮋɦĥȟʰᴴḣḥḧḩḫẖₕℋℌℍℎ𜳝",
	"iіıɩιɪꭵìíîïĩīĭįİǐȉȋᴵᵢḭḯỉịⁱℐℑℹⅈⅰ𜳞",
	"jјϳᴊյꭻʝĵǰʲᴶⅉⱼ𜳟",
	"kкκᴋꮶƙķǩᴷᵏḱḳḵₖ𜳠",
	"lӏʟłƚꮮĺļľˡᴸḷḹḻḽₗℒℓⅼ𜳡",
	"mмᴍꮇɱᴹᵐḿṁṃₘℳⅿ𜳢",
	"nпոηɴռɲñńņňǹᴺṅṇṉṋⁿₙℕ𜳣",
	"oоοօσᴏ०೦ഠ໐ⲟøɵºòóôõöōŏőơǒǫǭȍȏȫȭȯȱᴼᵒṍṏṑṓọỏốồổỗộớờởỡợₒℴ𜳤",
	"pрρᴘꮲƿᴾᵖṕṗₚℙ𜳥",
	"qԛզգɋℚꟴ𐞥𜳦",
	"rгᴦʀꭱꮁɾɼŕŗřȑȓʳᴿᵣṙṛṝṟℛℜℝ𜳧",
	"sѕꜱꮪʂƨśŝşšſșˢṡṣṥṧṩẛₛ𜳨",
	"tтτᴛꭲŧƭţťțᵀᵗṫṭṯṱẗₜ𜳩",
	"uυսцᴜμʋꞟùúûüũūŭůűųưǔǖǘǚǜȕȗᵁᵘᵤṳṵṷṹṻụủứừửữự𜳪",
	"vѵνᴠꮩᵛᵥṽṿⅴⱽ𜳫",
	"wԝωᴡѡաꮃŵʷᵂẁẃẅẇẉẘ𜳬",
	"xхχ×ⲭˣẋẍₓⅹ𜳭",
	"yуγүʏꭹƴýÿŷȳʸẏẙỳỵỷỹ𜳮",
	"zᴢꮓƶźżžᶻẑẓẕℤℨ𜳯",
}
