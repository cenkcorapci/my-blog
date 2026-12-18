---
title: Optimizing Models
date: 2026-04-24
tags: model optimization
---
# Optimizing Deep Learning Models
Where I'm workign right now, we have a [distilBERT](https://huggingface.co/docs/transformers/model_doc/distilbert) model in production. We want to optimize it for scalability reasons and we also have some academic research budget that we can use to see what we can do further. While 
I'm diving deeper on this, I thought it would be a good idea to keep my study notes and toy code snippets as a long blog post.
**Full disclaimer;** I'm using agentic coding to try out some of my ideas.

## So what Is Model Optimization?

Model optimization means improving a machine learning system on one or more of these axes:

* **Latency** — faster responses
* **Throughput** — more requests per second
* **Memory** — less RAM / VRAM usage
* **Cost** — cheaper infrastructure
* **Energy** — lower power use
* **Quality retention** — minimal accuracy loss

This also means, while optimizing the model, we can lose some of the precision of the model. This part is where my research/trials is taking place. We don't want to lose too much on our accuracy metrics while trying to make it run faster.
