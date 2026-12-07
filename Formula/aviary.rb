# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.103'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.103/aviary_v1.0.103_darwin_arm64.tar.gz'
      sha256 'f30ffd2f60706216f7d57d3eaf519805d267550b2f86d2689db3284906ee099e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.103/aviary_v1.0.103_darwin_amd64.tar.gz'
      sha256 'cbc980042b129897dfbec091ff3698ecbf60ed4ddf0527866bcd82045e191373'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.103/aviary_v1.0.103_linux_arm64.tar.gz'
      sha256 '33f8d05fdb166f7c0aae67b85feb3c61063cc494276e451120be0c7d7068698a'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.103/aviary_v1.0.103_linux_amd64.tar.gz'
      sha256 'db7a431adcdbf1f4b3972bd3ef97c87f3b4fa779d4c407758245f1d643168f2b'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
