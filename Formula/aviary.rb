# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.123'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.123/aviary_v1.0.123_darwin_arm64.tar.gz'
      sha256 'd20275e5ae4822c86eeca2e9b61a77822e8acd859ec9e56d598838e6fe9408b9'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.123/aviary_v1.0.123_darwin_amd64.tar.gz'
      sha256 '6d6fccf3bf79ac976adb4185ec6ca118f9eb01832da5ce1f765fd209218b1023'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.123/aviary_v1.0.123_linux_arm64.tar.gz'
      sha256 'e0a94307b08afd39925f32e4c884e4b24e2620567941e84358d19cf8efe99f7e'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.123/aviary_v1.0.123_linux_amd64.tar.gz'
      sha256 '4c509f2998b4ea57a6a74bebb862074a8cedf522de0e9388092b250e98310522'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
