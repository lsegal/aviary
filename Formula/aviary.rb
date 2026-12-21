# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.264'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.264/aviary_v1.0.264_darwin_arm64.tar.gz'
      sha256 'a8a19f90b1016a884e855e20c90876fb4b2d1af7b94b3853f534cb73c7912aaa'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.264/aviary_v1.0.264_darwin_amd64.tar.gz'
      sha256 '71e0a4b2f3da98d21f92b37d9295a81f72793000359f3eaff010628062b8194e'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.264/aviary_v1.0.264_linux_arm64.tar.gz'
      sha256 '626c466bbe0a8c4d47160129783716696011dbd6f0ec8e7140e0d9039b6057b2'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.264/aviary_v1.0.264_linux_amd64.tar.gz'
      sha256 '508b7132b1fcc77c7b32f20a3fccc201aaaa57a9418b649815147dee60bf0919'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
