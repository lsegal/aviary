# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.121'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.121/aviary_v1.0.121_darwin_arm64.tar.gz'
      sha256 '3fa1a22c4b2fffd3619c59248a332df4c1117415d95639c1185572a0b08604b0'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.121/aviary_v1.0.121_darwin_amd64.tar.gz'
      sha256 '35b12ce6bdebb1322d0c0c59a51d330794fd7261bbc916438eb5a25363e8c00f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.121/aviary_v1.0.121_linux_arm64.tar.gz'
      sha256 '4b2c125b9ff7f609f61b72e170e41dd27dbf5df2cc43898e29192cfc3e73cb1e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.121/aviary_v1.0.121_linux_amd64.tar.gz'
      sha256 'c5b9f51e1c488cc712379e26af93e9eec459ad9f5d6b72dac1475a567cc84a98'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
