# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.343'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.343/aviary_v1.0.343_darwin_arm64.tar.gz'
      sha256 'a0b597fd847e6f0a4598c0d4493c21f2d1a5426860fc4931182951265aca7eb7'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.343/aviary_v1.0.343_darwin_amd64.tar.gz'
      sha256 '50a52549c96980d76d4f22ec5abf3d414d43190f4d27f599c682a058f1356cb2'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.343/aviary_v1.0.343_linux_arm64.tar.gz'
      sha256 '8fb651e1c36a692c1c8e0521e60d86a4cd23eb380d8c4d854b08b853989db9c5'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.343/aviary_v1.0.343_linux_amd64.tar.gz'
      sha256 'f48a5b95e52a3ca14f58e790f54f144621557a2ad6704666b5b6834a1cc99f37'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
