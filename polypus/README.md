# Debugging tool for your distributed system

## Introduction

Polypus is a research tool developed at DEDIS. It offers a visualization and
analysis workflow for distributed systems.

Polypus is a web-based application that connects to your nodes. To use Polypus
you
must go to [https://polypus.dedis.ch](https://polypus.dedis.ch) and provide the
configuration of your system. In this package we provide a simple ready-to-use
script that runs nodes and gives you the Polypus configuration.

The script allows you to test a **broadcast** of messages and **tag** operations
(to check
your Paxos implementation), among a set of N nodes.

## Quick setup

1. From this folder, run a set of nodes with `NUM_PEERS=4 go run .`.
2. Disable logging in your nodes by setting the `GLOG` environment variable to
   `no`.
3. Copy the Polypus configuration, open
[Polypus](https://polypus.dedis.ch), enter the configuration with the gear icon
at the top right, and start visualizing your system:
4. You can then play around by broadcasting messages and using the tag
   functionality. Note that you can change the number of nodes, and additionally
provide a `LOG_FILE=log.json` variable when you launch the script, which will
save the logging activity into a file.

## Polypus features

### Replay

Polypus offers live and replay functionalities. By default it shows the live
activity, but you can stop the live with the cross icon at the bottom, and then
start dragging through history with the timeline. You can play and set the speed
with the clock icon on the far right.

### Check the content of messages

Click on any message to see its content. We display the full content of messages:

### Expand, hide, focus

Use the buttons on the top right to configure the view. You can resize, hide the
activity of nodes, and focus on a single node.

## Support

Polypus is still in development and you might find some bugs or unexpected
behavior. In our mission to help you as much as possible we welcome any
feedback.

For support, remarks, or anything concerning Polypus, please open an issue in
this repository.
