# frozen_string_literal: true

# Installs the Aviary CLI and server from its GitHub release binaries.
class Aviary < Formula
  desc 'Aviary: the AI Agent Nest'
  homepage 'https://aviary.bot'
  license 'MIT'
  version '1.0.222'

  on_macos do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.222/aviary_v1.0.222_darwin_arm64.tar.gz'
      sha256 '65d90ab25078e845bb7f1133ff92aa2967d28a641c37e711fec7da8881a78e33'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.222/aviary_v1.0.222_darwin_amd64.tar.gz'
      sha256 '221cceeb7d51c3abf2684ad80ab59996fdb9906bc26e1525f45f9b9dfa6e1ea5'
    end
  end

  on_linux do
    on_arm do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.222/aviary_v1.0.222_linux_arm64.tar.gz'
      sha256 'e2654f3113b73a9d7d7e42936fa3fe04c3859d808ea3a8660e0aa76283a1f059'
    end

    on_intel do
      url 'https://github.com/lsegal/aviary/releases/download/v1.0.222/aviary_v1.0.222_linux_amd64.tar.gz'
      sha256 '2be3294b2d7ec8296738ac379661d6595df4d5fb123f9dfa2080efa54a3a65c0'
    end
  end

  def install
    bin.install 'aviary'
  end

  test do
    assert_match version.to_s, shell_output("#{bin}/aviary version")
  end
end
