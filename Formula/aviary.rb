# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.167'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.167/aviary_v1.0.167_darwin_arm64.tar.gz'
      sha256 '8e15d65a0b9c319de3bad57c7ebd531e370df2ceac4393b6eb066e70d55cc7ba'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.167/aviary_v1.0.167_darwin_amd64.tar.gz'
      sha256 'cd9b0ba1c305d090f06f8bc53b43db5a07821d8ac05406801687a2f252581234'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.167/aviary_v1.0.167_linux_arm64.tar.gz'
      sha256 '16a082793047348b7104a3119a71a6d94d149eec20f0bebed4e0af44bd3fd185'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.167/aviary_v1.0.167_linux_amd64.tar.gz'
      sha256 'f78957fcfc4b15682d8d89485f2d59be0abbe2484d42efc5237f8ec40e76c431'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
