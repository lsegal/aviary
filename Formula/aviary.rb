# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.332'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.332/aviary_v1.0.332_darwin_arm64.tar.gz'
      sha256 '37853cf61f9c7b722206cce0a71d7fe239510c20b0dcc378dd7956931a30cac3'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.332/aviary_v1.0.332_darwin_amd64.tar.gz'
      sha256 'acffff84859afeb5f375bb4cd58e314c761ff964185a852088857a6c7fa1773f'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.332/aviary_v1.0.332_linux_arm64.tar.gz'
      sha256 '1524459616fc049503a7e1db77464d43d09cf52bd2afc57ae4018f34d86676cb'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.332/aviary_v1.0.332_linux_amd64.tar.gz'
      sha256 '3ec6e875189d5bbc46b9be93d292e8f5855a8062376891bf5cc13311e56bac5f'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
