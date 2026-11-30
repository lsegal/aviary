# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.43'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.43/aviary_v1.0.43_darwin_arm64.tar.gz'
      sha256 '965afd2bfca28139545e1514babbf98a427d316135a9d112d34604375237b637'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.43/aviary_v1.0.43_darwin_amd64.tar.gz'
      sha256 '19f25500f27ff085a4fd003ff41d235b0046b71e6a2ea925321428a667c5e6e7'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.43/aviary_v1.0.43_linux_arm64.tar.gz'
      sha256 '07d037e8b6ccb79a8a3e8e40da3f1cad124b12b877a6ab2ac3cbf92cf1af35b1'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.43/aviary_v1.0.43_linux_amd64.tar.gz'
      sha256 'a6111925c166ac81e58b224d54e77de8e3e20d5157c69289b375fb5ac29f02f8'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
