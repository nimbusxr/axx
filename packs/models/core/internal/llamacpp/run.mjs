// Runs GGUF models with llama.cpp (node-llama-cpp) for axx's tests of stubs.
// It reads a JSON list of jobs on stdin, each a model's path and either texts
// to tokenize (as llama.cpp does without special tokens), texts to embed (an
// embedding context's, as an app gets a text's embedding), a query's and
// documents' pairs to rank (a ranking context's: its score's sigmoid) or
// chats to answer
// (a system prompt, a user's prompt and a temperature, each in a context of
// its own, as an app runs a chat session), and writes their results, as a
// JSON list, on stdout.
import { getLlama, LlamaChatSession, resolveChatWrapper } from 'node-llama-cpp';

// The day the chats are on: the 12th of a month. Llama 3.1's and 3.2's chat
// templates write today's date into every prompt ("Today Date: 12 Jul 2024"),
// and its "12" is the last piece of a mapping's text ("... at number 12") in
// a prompt that has the rest of it ("... at number 13"). A stub looks for a
// text's tokens in their order, each next to the last, so it does not answer
// that mapping; when it looked for the pieces anywhere in the prompt it did,
// on the 12th of every month. One day, so that the tests ask the same thing
// every day, and that one, so that they ask this.
const today = new Date('2024-07-12T00:00:00');
const dated = { 'llama3.1': { todayDate: today }, 'llama3.2-lightweight': { todayDate: today } };

let input = '';
for await (const chunk of process.stdin) input += chunk;
const jobs = JSON.parse(input);
const llama = await getLlama({ logLevel: 'error', gpu: 'auto' });
const results = [];
for (const job of jobs) {
	if (job.tokenize) {
		const model = await llama.loadModel({ modelPath: job.model, vocabOnly: true });
		results.push({ tokens: job.tokenize.map((t) => Array.from(model.tokenize(t, false))) });
		await model.dispose();
		continue;
	}
	const model = await llama.loadModel({ modelPath: job.model, gpuLayers: job.gpu ? 'max' : 0 });
	if (job.rank) {
		const context = await model.createRankingContext({ contextSize: 512 });
		const scores = [];
		for (const pair of job.rank) scores.push(await context.rank(pair.query, pair.document));
		await context.dispose();
		results.push({ scores });
		await model.dispose();
		continue;
	}
	if (job.embed) {
		const context = await model.createEmbeddingContext({ contextSize: 512 });
		const embeddings = [];
		for (const text of job.embed) embeddings.push((await context.getEmbeddingFor(text)).vector);
		await context.dispose();
		results.push({ embeddings });
		await model.dispose();
		continue;
	}
	const answers = [];
	// The model's own chat template, as a session finds it, on that day.
	const chatWrapper = resolveChatWrapper(model, { customWrapperSettings: dated });
	for (const chat of job.chats) {
		const context = await model.createContext({ contextSize: 4096, flashAttention: !!job.flashAttention });
		const session = new LlamaChatSession({ contextSequence: context.getSequence(), systemPrompt: chat.system || undefined, chatWrapper });
		answers.push(await session.prompt(chat.prompt, { temperature: chat.temperature, maxTokens: chat.maxTokens || 256 }));
		await context.dispose();
	}
	results.push({ answers });
	await model.dispose();
}
process.stdout.write(JSON.stringify(results));
