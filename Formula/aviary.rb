# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.227'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.227/aviary_v1.0.227_darwin_arm64.tar.gz'
      sha256 '66cfb7e9349982d6b922c98a3b756fc56a03cc16ceeee74b62fe8651bc5fa65f'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.227/aviary_v1.0.227_darwin_amd64.tar.gz'
      sha256 'c7bdd85b8b2c0518ef9c2866c478d85b47dce6d3d92b8720ed71b3b515957149'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.227/aviary_v1.0.227_linux_arm64.tar.gz'
      sha256 '0a93a85a6f4135126b99d8af0b670d4fee3e5a16d029f2bb576823b4792b25f9'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.227/aviary_v1.0.227_linux_amd64.tar.gz'
      sha256 'b3835f4bbac5996f2450757c5a2ec87fb114f2cb6ccb9c425fc2da9f9f683a4a'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
