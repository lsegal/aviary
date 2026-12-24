# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.292'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.292/aviary_v1.0.292_darwin_arm64.tar.gz'
      sha256 '810221a440d13c880e6c0ece77649ba44ceb496b04176982495f9637e8c08ce8'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.292/aviary_v1.0.292_darwin_amd64.tar.gz'
      sha256 'e6417908422bb0a75218fd7d1b45a981d09ce69bf519a131eab0dbf205a7577c'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.292/aviary_v1.0.292_linux_arm64.tar.gz'
      sha256 'c8b853e3c07cceec02e794b2bfb68bbcf0fb21d7560b0c996214127c40ec3716'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.292/aviary_v1.0.292_linux_amd64.tar.gz'
      sha256 'e996322343f58e22b764a9e1aa10e1799e2287d2321278dd012bb1f7439842e0'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
